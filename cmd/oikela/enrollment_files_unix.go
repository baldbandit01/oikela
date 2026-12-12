//go:build !windows

package main

import "os"

func protectEnrollmentDirectory(string) error { return nil }

func privateEnrollmentDirectory(info os.FileInfo, _ string) bool {
	return info.Mode().Perm() == 0700
}

func replaceEnrollmentRecord(source, destination, dir string) error {
	if err := os.Rename(source, destination); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
