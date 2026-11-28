package server

// Virtual world folders arrive in phase 5 (config/folders.json). Until then every world is at the root.

func (m *WorldManager) initFolders() error     { return nil }
func (m *WorldManager) folderOf(string) string { return "" }
func (m *WorldManager) forgetFolder(string)    {}
func (m *WorldManager) MoveWorld(string, string) error {
	return badRequest("world folders are not available yet")
}
