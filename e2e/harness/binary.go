package harness

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// BinaryEnv names the environment variable that selects the binary under test.
const BinaryEnv = "MYDATA_BIN"

// ResolveBinary returns the binary under test: $MYDATA_BIN if set (resolved
// to an absolute path), otherwise a fresh build of backendDir/cmd/mydata
// placed in outDir.
func ResolveBinary(backendDir, outDir string) (string, error) {
	if bin := os.Getenv(BinaryEnv); bin != "" {
		if lp, err := exec.LookPath(bin); err == nil {
			bin = lp
		}
		abs, err := filepath.Abs(bin)
		if err != nil {
			return "", err
		}
		info, err := os.Stat(abs)
		if err != nil {
			return "", fmt.Errorf("%s=%s: %w", BinaryEnv, bin, err)
		}
		if info.IsDir() || info.Mode().Perm()&0o111 == 0 {
			return "", fmt.Errorf("%s=%s: not an executable file", BinaryEnv, bin)
		}
		return abs, nil
	}
	out := filepath.Join(outDir, "mydata")
	cmd := exec.Command("go", "build", "-o", out, "./cmd/mydata")
	cmd.Dir = backendDir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("building %s/cmd/mydata: %w", backendDir, err)
	}
	return out, nil
}
