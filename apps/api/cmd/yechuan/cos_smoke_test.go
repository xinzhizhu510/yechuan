package main

import (
	"context"
	"crypto/sha256"
	"hash/crc64"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/demo"
	"yechuan/internal/httpapi"
	"yechuan/internal/storage"
)

// 只拦截测试进程中的 SDK 网络传输。使用正式的签名、对象键、配置、路由和 MySQL 事务。
type mockBucket struct {
	mu                  sync.Mutex
	objects             map[string][]byte
	failImport, corrupt bool
	corruptImports      bool
	interruptRead       func() bool
	puts, removed       int
	probes              map[string]bool
	deniedReads         int
}

var probePath = regexp.MustCompile("^/yechuan/admin/\\.yechuan-check/[a-f0-9]{32}$")

func (b *mockBucket) RoundTrip(r *http.Request) (*http.Response, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	w := httptest.NewRecorder()
	key := r.URL.Path
	auth, token := r.Header.Get("Authorization"), r.Header.Get("X-Cos-Security-Token")
	allowed := strings.Contains(auth, "q-ak=mock-id&") && token == "mock-token"
	// 新凭据只在后台专用用例开放，切换后新增的云文件必须使用新身份。
	if b.probes != nil {
		rotated := strings.Contains(auth, "q-ak=rotated-id&") && (token == "" || token == "deny-read")
		allowed = rotated || (allowed && !strings.HasPrefix(key, "/yechuan/admin/assets/"))
	}
	if r.URL.Scheme != "https" || r.URL.Host != "test-docs-1250000000.cos.ap-guangzhou.myqcloud.com" ||
		!strings.HasPrefix(key, "/yechuan/") || !strings.Contains(auth, "q-signature=") || !allowed {
		w.WriteHeader(403)
		return w.Result(), nil
	}
	switch r.Method {
	case http.MethodPut:
		data, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil {
			return nil, err
		}
		if b.probes != nil && probePath.MatchString(key) {
			if _, reused := b.probes[key]; reused || len(data) == 0 {
				w.WriteHeader(409)
				break
			}
			b.probes[key] = false
		}
		b.puts++
		b.objects[key] = data
		// 已写入但响应报错。回滚也应清理这种对象。
		if b.failImport && strings.Contains(key, "/imports/") {
			w.WriteHeader(503)
			break
		}
		crc := crc64.Checksum(data, crc64.MakeTable(crc64.ECMA))
		w.Header().Set("X-Cos-Hash-Crc64ecma", strconv.FormatUint(crc, 10))
	case http.MethodGet:
		if b.interruptRead != nil && b.interruptRead() {
			return nil, context.Canceled
		}
		data, ok := b.objects[key]
		if !ok {
			w.WriteHeader(404)
			break
		}
		if _, probe := b.probes[key]; probe {
			b.probes[key] = true
			if token == "deny-read" {
				b.deniedReads++
				w.WriteHeader(403)
				_, _ = w.Write([]byte("mock-private"))
				break
			}
		}
		if b.corrupt || (b.corruptImports && strings.Contains(key, "/imports/")) {
			data = append([]byte(nil), data...)
			data[0] ^= 1
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	case http.MethodDelete:
		delete(b.objects, key)
		b.removed++
		w.WriteHeader(204)
	default:
		w.WriteHeader(405)
	}
	return w.Result(), nil
}

// 只由 make smoke 提供隔离库、随机端口和本次生成的测试凭据。
func TestCOSSmoke(t *testing.T) {
	if os.Getenv("YECHUAN_COS_SMOKE") != "1" {
		t.Skip("由 make smoke 在独立 MySQL 库中执行")
	}
	if os.Getenv("MYSQL_DATABASE") != "cos_test" || os.Getenv("MYSQL_HOST") != "127.0.0.1" || os.Getenv("MYSQL_PORT") == "" || os.Getenv("SMOKE_PASSWORD") == "" {
		t.Fatal("需要独立的测试配置")
	}
	db, err := database()
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := readinessStore{demo.Store{DB: db}}
	if err := store.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	count := func(query string, want int, args ...any) {
		t.Helper()
		var got int
		if err := db.WithContext(t.Context()).Raw(query, args...).Scan(&got).Error; err != nil || got != want {
			t.Fatalf("%s 期望 %d，得到 %d，错误 %v", query, want, got, err)
		}
	}
	count("SELECT COUNT(*) FROM users", 0)
	mockConfig(t)
	t.Setenv("YECHUAN_STORAGE_KEY", strings.Repeat("ab", 32))
	bucket := &mockBucket{objects: make(map[string][]byte)}
	previousTransport, previousLogger, previousMode := http.DefaultTransport, slog.Default(), gin.Mode()
	http.DefaultTransport = bucket
	slog.SetDefault(slog.New(slog.DiscardHandler))
	gin.SetMode(gin.ReleaseMode)
	defer func() {
		http.DefaultTransport = previousTransport
		slog.SetDefault(previousLogger)
		gin.SetMode(previousMode)
	}()
	runCase := func(mode string) {
		t.Helper()
		files, err := fileStorage()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(mode, "migration-") && mode != "migration-queue" {
			ctx, cancel := context.WithCancel(t.Context())
			var worker sync.WaitGroup
			worker.Go(func() { files.RunMigrations(ctx, db) })
			defer func() {
				cancel()
				worker.Wait()
			}()
		}
		srv := httptest.NewServer(httpapi.New(fstest.MapFS{}, store, httpapi.Team(db, files)))
		defer srv.Close()
		cmd := exec.CommandContext(t.Context(), "node", "../../../../scripts/team-smoke.mjs", srv.URL, mode)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SMOKE_PASSWORD=" + os.Getenv("SMOKE_PASSWORD"), "YECHUAN_SETUP_CODE=" + os.Getenv("YECHUAN_SETUP_CODE")}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("COS 测试 %q 失败 %v\n%s", mode, err, out)
		}
	}
	runCase("")
	// 独立的 cos_test 库也执行重建验收依赖的审计回滚与原操作号重试。
	// 与 scripts/smoke.sh 保持一致，只在该临时库短暂移开审计表。
	if err := db.WithContext(t.Context()).Exec("RENAME TABLE audit_log TO paused_audit").Error; err != nil {
		t.Fatal(err)
	}
	runCase("audit-failure")
	count("SELECT COUNT(*) FROM comment_replies", 4)
	if err := db.WithContext(t.Context()).Exec("RENAME TABLE paused_audit TO audit_log").Error; err != nil {
		t.Fatal(err)
	}
	runCase("audit-retry")
	count("SELECT COUNT(*) FROM comment_replies", 5)
	count("SELECT COUNT(*) FROM audit_log WHERE action='comment.reply'", 5)
	count("SELECT COUNT(*) FROM assets WHERE OCTET_LENGTH(content)=0", 10)
	count("SELECT COUNT(*) FROM book_import_parts", 0)
	count("SELECT COUNT(*) FROM storage_objects WHERE kind='assets'", 10)
	count("SELECT COUNT(*) FROM storage_objects WHERE kind='imports'", 3)
	if len(bucket.objects) != 13 || bucket.puts != 13 {
		t.Fatal("预览、重复操作或未授权操作触发了额外上传")
	}

	bucket.failImport = true
	runCase("storage-failure")
	count("SELECT COUNT(*) FROM storage_objects", 13)
	count("SELECT COUNT(*) FROM assets", 10)
	count("SELECT COUNT(*) FROM book_imports", 3)
	if len(bucket.objects) != 13 || bucket.removed == 0 {
		t.Fatal("上传出错后对象未清理")
	}
	bucket.failImport = false
	t.Setenv("YECHUAN_STORAGE_DRIVER", "mysql")
	t.Setenv("YECHUAN_COS_PREFIX", "changed")
	runCase("restart")
	runCase("storage-local")
	count("SELECT COUNT(*) FROM assets WHERE OCTET_LENGTH(content)>0", 2)
	count("SELECT COUNT(*) FROM book_import_parts", 1)
	count("SELECT COUNT(*) FROM storage_objects", 13)
	mockConfig(t)
	runCase("storage-mixed")
	count("SELECT COUNT(*) FROM storage_objects", 14)
	bucket.corrupt = true
	runCase("storage-corrupt")
	resetStorage(t)
	runCase("storage-unavailable")

	// 已有 14 个真实业务位置。逐次重建服务，但保持同一测试库和同一个内存桶。
	bucket.corrupt = false
	bucket.probes = make(map[string]bool)
	mockConfig(t)
	removed := bucket.removed
	runCase("storage-admin-switch")
	if len(bucket.objects) != 14 || len(bucket.probes) != 1 || bucket.removed != removed+1 {
		t.Fatal("测试不应保存对象，拒绝、过期或重复操作不应发起试写")
	}
	count("SELECT COUNT(*) FROM assets WHERE name='后台本地写入.txt' AND OCTET_LENGTH(content)>0", 1)
	count("SELECT COUNT(*) FROM storage_settings WHERE version=1 AND OCTET_LENGTH(sealed_config)>0 AND LOCATE(?,sealed_config)=0 AND LOCATE(?,sealed_config)=0 AND LOCATE(?,sealed_config)=0", 1, "mock-id", "mock-key", "mock-token")

	resetStorage(t)
	runCase("storage-admin-enable")
	// 重复部署会重新执行独立迁移，不得重置后台保存的目标或凭据。
	if err := storage.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	runCase("storage-admin-restart")
	// 两次显式成功测试、两次读权限失败（测试和保存各一次）、一次启用前复测。
	if len(bucket.objects) != 16 || len(bucket.probes) != 5 || bucket.removed != removed+5 || bucket.deniedReads != 2 {
		t.Fatal("测试对象的读写、权限失败或清理次数与预期不符")
	}
	for key, read := range bucket.probes {
		if _, exists := bucket.objects[key]; !read || exists {
			t.Fatal("测试连接必须读回并清理试写对象，读失败也必须清理")
		}
	}
	count("SELECT COUNT(*) FROM storage_settings WHERE version=2 AND OCTET_LENGTH(sealed_config)>0 AND LOCATE(?,sealed_config)=0 AND LOCATE(?,sealed_config)=0", 1, "rotated-id", "rotated-key")
	count("SELECT COUNT(*) FROM storage_objects", 16)
	count("SELECT COUNT(*) FROM storage_objects o JOIN assets a ON a.id=o.record_id WHERE a.name IN ('后台云端写入.txt','后台重建写入.txt') AND OCTET_LENGTH(a.content)=0 AND o.object_key LIKE 'yechuan/admin/assets/%'", 2)
	for _, action := range []string{"storage.test", "storage.update"} {
		count("SELECT COUNT(*) FROM audit_log a JOIN users u ON a.user_id=u.id WHERE u.is_admin AND a.result='success' AND a.action=?", 2, action)
	}

	// 停止消费者后才切换故障开关和读取内存桶，避免与 SDK 的请求并发。
	originals := migrationDigests(t, db, bucket)
	if len(originals) != 20 {
		t.Fatal("迁移前的附件与导入原件数量不符")
	}
	previous := make(map[string][sha256.Size]byte)
	for key, data := range bucket.objects {
		previous[key] = sha256.Sum256(data)
	}
	checkFiles := func(total int) {
		t.Helper()
		if len(bucket.objects) != total || !maps.Equal(originals, migrationDigests(t, db, bucket)) {
			t.Fatal("迁移后文件内容不一致，或存在异常对象")
		}
		for key, sum := range previous {
			if sha256.Sum256(bucket.objects[key]) != sum {
				t.Fatal("原 COS 对象被修改或删除")
			}
		}
	}
	runCase("migration-queue")
	count("SELECT COUNT(*) FROM storage_migrations WHERE status='queued' AND active=1", 1)
	count("SELECT COUNT(*) FROM storage_objects", 16)
	checkFiles(16)
	// 让第一个文件提交，第二次读取中断服务。重建时应从第二个文件继续，且无失败项。
	files, err := fileStorage()
	if err != nil {
		t.Fatal(err)
	}
	interruptDownload(t, files, db, bucket)
	count("SELECT COUNT(*) FROM storage_migrations WHERE status='running' AND active=1 AND succeeded=1 AND failed=0", 1)
	count("SELECT COUNT(*) FROM storage_migration_items i JOIN storage_migrations m ON m.id=i.job_id WHERE m.active=1 AND i.state='pending'", 15)
	count("SELECT COUNT(*) FROM storage_objects", 15)
	checkFiles(16)
	if err := storage.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	runCase("migration-download")
	count("SELECT COUNT(*) FROM storage_objects", 0)
	count("SELECT COUNT(*) FROM assets WHERE OCTET_LENGTH(content)>0", 16)
	count("SELECT COUNT(*) FROM book_import_parts", 6)
	count("SELECT COUNT(*) FROM book_import_parts WHERE OCTET_LENGTH(content)=4194304", 2)
	checkFiles(16)

	// 只破坏上传后原件的回读内容，长度不变。迁移应保留原分段，清理未通过校验的对象。
	bucket.corruptImports = true
	runCase("migration-partial")
	count("SELECT COUNT(*) FROM storage_objects WHERE kind='assets'", 16)
	count("SELECT COUNT(*) FROM storage_objects WHERE kind='imports'", 0)
	count("SELECT COUNT(*) FROM assets WHERE OCTET_LENGTH(content)=0", 16)
	count("SELECT COUNT(*) FROM book_import_parts", 6)
	checkFiles(32)
	bucket.corruptImports = false
	runCase("migration-retry")
	count("SELECT COUNT(*) FROM storage_objects WHERE object_key LIKE 'yechuan/admin/%'", 20)
	count("SELECT COUNT(*) FROM book_import_parts", 0)
	count("SELECT COUNT(*) FROM storage_settings WHERE version=2", 1)
	count("SELECT COUNT(*) FROM storage_migrations WHERE active=1", 0)
	count("SELECT COUNT(*) FROM storage_migration_items WHERE state='done'", 36)
	checkFiles(36)
	for action, want := range map[string]int{"start": 3, "cancel": 1, "retry": 1} {
		count("SELECT COUNT(*) FROM audit_log a JOIN users u ON a.user_id=u.id WHERE u.is_admin AND a.result='success' AND a.action=?", want, "storage.migration."+action)
	}
}

func interruptDownload(t *testing.T, files *storage.Manager, db *gorm.DB, bucket *mockBucket) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	reads := 0
	bucket.interruptRead = func() bool {
		reads++
		if reads == 2 {
			cancel()
			return true
		}
		return false
	}
	defer func() { bucket.interruptRead = nil }()
	files.RunMigrations(ctx, db)
	if reads != 2 || ctx.Err() != context.Canceled {
		t.Fatal("未能在第二个文件的读取过程中停止后台任务")
	}
}

// 从当前实际位置读取所有文件，覆盖回收站、未引用附件和分段原件，不依赖迁移任务自身的校验结果。
func migrationDigests(t *testing.T, db *gorm.DB, bucket *mockBucket) map[string][sha256.Size]byte {
	t.Helper()
	var parts []struct {
		FileID  string
		Content []byte
	}
	if err := db.WithContext(t.Context()).Raw(`
		SELECT CONCAT('assets/',id) AS file_id, content, 0 AS part_number FROM assets WHERE OCTET_LENGTH(content)>0
		UNION ALL SELECT CONCAT('imports/',book_id), content, part_number FROM book_import_parts
		ORDER BY file_id,part_number`).Scan(&parts).Error; err != nil {
		t.Fatal(err)
	}
	files := make(map[string][]byte)
	for _, p := range parts {
		files[p.FileID] = append(files[p.FileID], p.Content...)
	}
	var objects []struct{ FileID, ObjectKey string }
	if err := db.WithContext(t.Context()).Raw("SELECT CONCAT(kind,'/',record_id) AS file_id,object_key FROM storage_objects").Scan(&objects).Error; err != nil {
		t.Fatal(err)
	}
	for _, o := range objects {
		data, ok := bucket.objects["/"+o.ObjectKey]
		if !ok || len(files[o.FileID]) != 0 {
			t.Fatal("已登记的云文件不存在或本地仍有重复内容")
		}
		files[o.FileID] = data
	}
	sums := make(map[string][sha256.Size]byte)
	for id, data := range files {
		sums[id] = sha256.Sum256(data)
	}
	return sums
}
