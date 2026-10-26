package api

// sessionValue — значение cookie старого формата «логин:роль»: currentUser его ещё принимает.
func sessionValue(login, role string) string { return login + ":" + role }
