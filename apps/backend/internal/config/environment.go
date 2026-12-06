package config

import (
	"errors"
	"io/fs"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// Settings looks up environment values.
type Settings func(string) string

// Environment resolves variables from the process environment first, then an optional .env file.
func Environment() (Settings, error) {
	values, err := godotenv.Read(".env")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		// Syntax errors can contain the original line, including secret values.
		return nil, errors.New("cannot read .env; check file permissions and dotenv syntax")
	}
	return func(name string) string {
		if probed, ok := strings.CutPrefix(name, setProbe); ok {
			if _, set := os.LookupEnv(probed); set {
				return setAnswer
			}
			if _, set := values[probed]; set {
				return setAnswer
			}
			return ""
		}
		if value, ok := os.LookupEnv(name); ok {
			return value
		}
		return values[name]
	}, nil
}
