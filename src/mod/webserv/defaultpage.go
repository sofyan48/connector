package webserv

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
)

/*
	defaultpage.go

	The page that new web roots start with. Web roots of older versions have an older one, which
	is replaced as long as nobody changed it
*/

// SHA-256 of the default pages of Zoraxy and of older versions of Connector. Add the one of
// templates/index.html here before changing it:
//
//	shasum -a 256 templates/index.html
var formerDefaultPages = []string{
	"f3e947fa3167829b4adf981c4bf2fc8a04c785fcc0d6892f6f4ac2e3de021ffb", //Zoraxy, 2023
	"09e9d976cadd83e94cd9cdc7357d15622014eebbec64925c41fe6fec7a252e83", //Zoraxy, 2024
	"3ca024007702d2fb66d9e15753e9f896038038f3da6517d26ace468507c5f4c0", //Zoraxy, 2026
	"2fe658f8848e5983383d199b304213e4e9c2f2a0ff1b4df97b7a13df2cdfccd3", //Connector, 2026-12-25
	"72d1e54e14049ec165c93eb9059b1d937e4da2ec064b58230db96a45c7b3e92d", //Connector, 2026-12-25
}

func isFormerDefaultPage(content []byte) bool {
	//Builds from a Windows checkout can have other line ends
	sum := sha256.Sum256(bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n")))
	return slices.Contains(formerDefaultPages, hex.EncodeToString(sum[:]))
}

// updateDefaultPage replaces an unchanged default page of an older version with the current one.
// Any other page belongs to the user and is kept
func updateDefaultPage(webRoot string) (updated bool, err error) {
	path := filepath.Join(webRoot, "html", "index.html")
	content, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil //Removed by the user
	}
	if err != nil || !isFormerDefaultPage(content) {
		return false, err
	}
	page, err := templates.ReadFile("templates/index.html")
	if err != nil {
		return false, err
	}
	return true, os.WriteFile(path, page, 0775)
}
