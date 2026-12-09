package options_test

import (
	"testing"

	"github.com/vk-cs/sdk-go/base/client/options"
)

func TestCredentials_Getters_NilReceiver(t *testing.T) {
	t.Parallel()

	var c *options.Credentials

	if got := c.GetKeystoneURL(); got != "" {
		t.Errorf("GetKeystoneURL() = %q, want empty", got)
	}
	if got := c.GetUsername(); got != "" {
		t.Errorf("GetUsername() = %q, want empty", got)
	}
	if got := c.GetPassword(); got != "" {
		t.Errorf("GetPassword() = %q, want empty", got)
	}
	if got := c.GetProjectID(); got != "" {
		t.Errorf("GetProjectID() = %q, want empty", got)
	}
	if got := c.GetDomain(); got != "" {
		t.Errorf("GetDomain() = %q, want empty", got)
	}
}

func TestCredentials_Getters_Populated(t *testing.T) {
	t.Parallel()

	c := &options.Credentials{
		KeystoneURL: "https://keystone.test",
		Username:    "user",
		Password:    "pass",
		ProjectID:   "pid",
		Domain:      "domain",
	}

	if got := c.GetKeystoneURL(); got != "https://keystone.test" {
		t.Errorf("GetKeystoneURL() = %q", got)
	}
	if got := c.GetUsername(); got != "user" {
		t.Errorf("GetUsername() = %q", got)
	}
	if got := c.GetPassword(); got != "pass" {
		t.Errorf("GetPassword() = %q", got)
	}
	if got := c.GetProjectID(); got != "pid" {
		t.Errorf("GetProjectID() = %q", got)
	}
	if got := c.GetDomain(); got != "domain" {
		t.Errorf("GetDomain() = %q", got)
	}
}
