//go:build !windows

package steam

// OpenTrailerWindow falls back to default browser on non-Windows platforms.
func OpenTrailerWindow(m MovieItem, gameTitle, storeURL string) (bool, string, error) {
	u, err := PlayerURL(m, gameTitle, storeURL)
	return false, u, err
}
