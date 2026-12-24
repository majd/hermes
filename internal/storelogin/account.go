package storelogin

type Account struct {
	PasswordToken       string `json:"passwordToken,omitempty"`
	DirectoryServicesID string `json:"directoryServicesIdentifier,omitempty"`
	StoreFront          string `json:"storeFront,omitempty"`
	Pod                 string `json:"pod,omitempty"`
}
