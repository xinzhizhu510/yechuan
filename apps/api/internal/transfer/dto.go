package transfer

type issue struct {
	Code    string `json:"code"`
	Path    string `json:"path"`
	Message string `json:"message"`
}
type reportItem struct {
	Path   string `json:"path"`
	Title  string `json:"title"`
	Kind   string `json:"kind"`
	Parent int    `json:"parent"`
	ID     string `json:"id"`
}
type report struct {
	BookID      string       `json:"bookId"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Filename    string       `json:"filename"`
	Digest      string       `json:"sha256"`
	Format      string       `json:"format"`
	Documents   int          `json:"documents"`
	Folders     int          `json:"folders"`
	Assets      int          `json:"assets"`
	Items       []reportItem `json:"items"`
	Issues      []issue      `json:"issues"`
	CreatedAt   string       `json:"createdAt"`
}
type previewResponse struct {
	Token  string `json:"token"`
	Report report `json:"report"`
}
type historyResponse struct {
	Report *report `json:"report"`
}
