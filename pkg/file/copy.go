// Copyright 2021 The TrueBlocks Authors. All rights reserved.
// Use of this source code is governed by a license that can
// be found in the LICENSE file.

package file

import (
	"io"
	"os"
)

// Copy replaces the contents of destPath with those of sourcePath. The destination is
// truncated first: without that, copying a shorter file over a longer one left the
// longer file's tail behind (#4180).
func Copy(destPath, sourcePath string) (int64, error) {
	source, err := os.OpenFile(sourcePath, os.O_RDONLY, 0)
	if err != nil {
		return 0, err
	}
	defer source.Close()

	dest, err := os.OpenFile(destPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return 0, err
	}
	defer dest.Close()

	return io.Copy(dest, source)
}
