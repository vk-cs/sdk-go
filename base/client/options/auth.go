package options

type Authentication struct {
	Token *string
	Creds *Credentials
}

type Credentials struct {
	KeystoneURL string
	Username    string
	Password    string
	ProjectID   string
	Domain      string
}

func (o *Credentials) GetKeystoneURL() string {
	if o == nil {
		return ""
	}

	return o.KeystoneURL
}

func (o *Credentials) GetUsername() string {
	if o == nil {
		return ""
	}

	return o.Username
}

func (o *Credentials) GetPassword() string {
	if o == nil {
		return ""
	}

	return o.Password
}

func (o *Credentials) GetProjectID() string {
	if o == nil {
		return ""
	}

	return o.ProjectID
}

func (o *Credentials) GetDomain() string {
	if o == nil {
		return ""
	}

	return o.Domain
}
