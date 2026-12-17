package main

// openDefault opens file with its associated application.
func openDefault(file string) error { return startDetached("open", file) }

// showInFolder reveals path in Finder.
func showInFolder(path string) error { return startDetached("open", "-R", path) }
