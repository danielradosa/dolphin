package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func LoadBuoys(path string) (map[string]string, error) {
	buoys := make(map[string]string)

	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return buoys, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			buoys[strings.ToLower(fields[0])] = fields[1]
		}
	}

	return buoys, scanner.Err()
}

func AddBuoy(path, name, rawURL string) error {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || strings.ContainsAny(name, " \t") {
		return fmt.Errorf("bookmark name cannot be empty or have spaces")
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = fmt.Fprintf(f, "%s %s\n", name, rawURL)
	return err
}
