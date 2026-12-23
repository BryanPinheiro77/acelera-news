// Command admin-hash reads the admin password from standard input and prints
// the ADMIN_PASSWORD_HASH value for the API (ADR 0060). The password is never
// printed or logged.
package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"github.com/BryanPinheiro77/acelera-news/apps/api/internal/admin"
)

func main() {
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		fmt.Fprintln(os.Stderr, "admin-hash: provide the password on standard input")
		os.Exit(1)
	}
	hash, err := admin.HashPassword(strings.TrimRight(line, "\r\n"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "admin-hash:", err)
		os.Exit(1)
	}
	fmt.Println(hash)
}
