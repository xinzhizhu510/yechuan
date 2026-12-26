package team

import (
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
)

func Register(api *gin.RouterGroup, db *gorm.DB) {
	a := &auth{sessions: sessionService{db: db, setupCode: os.Getenv("YECHUAN_SETUP_CODE")}}
	core.GET(api, "/session", core.Public(a.session))
	api.POST("/setup", core.Public(a.setup))
	api.POST("/login", core.Public(a.login))
	api.POST("/logout", core.Public(a.logout))

	registerAccounts(api, db, a)
	registerSpaces(api, db)
	protected := core.Protected(db, CurrentUser)
	core.GET(api, "/users", protected(listUsers))
	api.POST("/users", protected(addUser))
	api.POST("/users/:uid", protected(setCreator))
	core.GET(api, "/books", protected(listBooks))
	api.POST("/books", protected(createBook))
	api.POST("/books/:book", protected(changeBook))
	core.GET(api, "/books/:book/members", protected(listMembers))
	api.POST("/books/:book/members", protected(updateMember))
	core.GET(api, "/search/folders", protected(listFolders))
	api.POST("/search/folders", protected(createFolder))
	api.POST("/search/folders/:folder", protected(changeFolder))
}

// 为旧的无参数选项列表保留数组响应。传入任一分页或搜索参数则启用受限分页。
func parseListQuery(raw string) (listQuery, error) {
	values, err := url.ParseQuery(raw)
	if err != nil || len(values["keyword"]) > 1 {
		return listQuery{}, invalidPage()
	}
	if !values.Has("page") && !values.Has("pageSize") && !values.Has("keyword") {
		return listQuery{}, nil
	}
	q := listQuery{Page: 1, Size: 20, Keyword: strings.TrimSpace(values.Get("keyword"))}
	for key, dest := range map[string]*int{"page": &q.Page, "pageSize": &q.Size} {
		if !values.Has(key) {
			continue
		}
		n, err := strconv.ParseUint(values.Get(key), 10, 31)
		if err != nil || len(values[key]) != 1 || n == 0 {
			return listQuery{}, invalidPage()
		}
		*dest = int(n)
	}
	if q.Size > 100 {
		return listQuery{}, invalidPage()
	}
	return q, nil
}

func invalidPage() error {
	return core.Error(400, "invalid_page", "请使用有效页码，每页 1 至 100 条")
}

func listResponse[T any](page pageResponse[T], err error) (any, error) {
	if err != nil {
		return nil, err
	}
	if page.Page == 0 {
		return page.Items, nil
	}
	return page, nil
}

func listUsers(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	q, err := parseListQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, err
	}
	return listResponse(users(c.Request.Context(), tx, u, q))
}

func addUser(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req createUserRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	return nil, createUser(c.Request.Context(), tx, u, req)
}

func setCreator(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req creatorRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	return nil, grantCreator(c.Request.Context(), tx, u, c.Param("uid"), req)
}

func listBooks(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	return visibleBooks(c.Request.Context(), tx, u.ID)
}

func createBook(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req bookFields
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	id, err := insertBook(c.Request.Context(), tx, u, req)
	if err != nil {
		return nil, err
	}
	return bookCreated{ID: id}, nil
}

func changeBook(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req change
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	return nil, updateBook(c.Request.Context(), tx, u, c.Param("book"), req)
}

func listMembers(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	q, err := parseListQuery(c.Request.URL.RawQuery)
	if err != nil {
		return nil, err
	}
	return listResponse(members(c.Request.Context(), tx, u, c.Param("book"), q))
}

func updateMember(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req memberRequest
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	return nil, changeMember(c.Request.Context(), tx, u, c.Param("book"), req)
}

func listFolders(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	return visibleFolders(c.Request.Context(), tx, u.ID)
}

func createFolder(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req folderFields
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	id, err := insertFolder(c.Request.Context(), tx, u.ID, req)
	return folderResult{ID: id}, err
}

func changeFolder(c *gin.Context, tx *gorm.DB, u core.User) (any, error) {
	var req folderChange
	if err := core.Decode(c.Request, &req); err != nil {
		return nil, err
	}
	id := c.Param("folder")
	return folderResult{ID: id}, updateFolder(c.Request.Context(), tx, u.ID, id, req)
}
