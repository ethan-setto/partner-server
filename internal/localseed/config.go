package localseed

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"gopkg.in/yaml.v3"
)

// AWSResources represents the aws_resources.yaml structure.
type AWSResources struct {
	SecretsManager []Secret `yaml:"secrets_manager"`
}

// Secret represents a Secrets Manager secret configuration.
type Secret struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Format      string `yaml:"format"`
	Note        string `yaml:"note"`
}

// LoadAWSResources loads the aws_resources.yaml file.
func LoadAWSResources() (*AWSResources, error) {
	// Get the directory of this source file
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		return nil, fmt.Errorf("failed to get current file path")
	}
	dir := filepath.Dir(filename)
	yamlPath := filepath.Join(dir, "aws_resources.yaml")

	data, err := os.ReadFile(yamlPath)
	if err != nil {
		return nil, fmt.Errorf("read aws_resources.yaml: %w", err)
	}

	var resources AWSResources
	if err := yaml.Unmarshal(data, &resources); err != nil {
		return nil, fmt.Errorf("parse aws_resources.yaml: %w", err)
	}

	return &resources, nil
}

// GetSecretName returns the Secrets Manager secret name.
func (r *AWSResources) GetSecretName(name string) string {
	for _, secret := range r.SecretsManager {
		if secret.Name == name {
			return secret.Name
		}
	}
	return ""
}
