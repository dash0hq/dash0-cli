package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestProfileFlagFragment_QuotesNamesAShellWouldSplit(t *testing.T) {
	assert.Equal(t, "", ProfileFlagFragment(""))
	assert.Equal(t, " --profile prod", ProfileFlagFragment("prod"))
	assert.Equal(t, " --profile 'my prod'", ProfileFlagFragment("my prod"))
	assert.Equal(t, ` --profile 'it'\''s'`, ProfileFlagFragment("it's"))
	assert.Equal(t, " --profile '$HOME'", ProfileFlagFragment("$HOME"))
}

func TestAgentLoginHint_QuotesTheProfileName(t *testing.T) {
	assert.Contains(t, AgentLoginHint(ProfileFlagFragment("my prod")), "`dash0 login --profile 'my prod'`")
}
