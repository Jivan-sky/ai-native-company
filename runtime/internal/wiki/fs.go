package wiki

import "io/fs"

func fsSkipDir(d fs.DirEntry) error { return fs.SkipDir }
