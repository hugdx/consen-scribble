package main

// openDefault opens file with its associated application.
func openDefault(file string) error {
	return startDetached("rundll32.exe", "url.dll,FileProtocolHandler", file)
}

// showInFolder opens Explorer with path selected.
func showInFolder(path string) error {
	return startDetached("explorer.exe", "/select,", path)
}
