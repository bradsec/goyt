package config

import "os"

func copyOwner(*os.File, os.FileInfo) error { return nil }
