package team

type storageRequest struct {
	Version      *uint32 `json:"version"`
	Driver       string  `json:"driver"`
	Bucket       string  `json:"bucket"`
	Region       string  `json:"region"`
	Prefix       string  `json:"prefix"`
	SecretID     string  `json:"secretId"`
	SecretKey    string  `json:"secretKey"`
	SessionToken string  `json:"sessionToken"`
}

type storageResponse struct {
	Version         uint32 `json:"version"`
	Source          string `json:"source"`
	Driver          string `json:"driver"`
	Bucket          string `json:"bucket"`
	Region          string `json:"region"`
	Prefix          string `json:"prefix"`
	CredentialsSet  bool   `json:"credentialsSet"`
	HasSessionToken bool   `json:"hasSessionToken"`
	LocationLocked  bool   `json:"locationLocked"`
}

type storageTestResult struct {
	OK bool `json:"ok"`
}
