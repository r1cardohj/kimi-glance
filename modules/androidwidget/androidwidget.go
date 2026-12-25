// Package androidwidget connects the Android companion UI to the native widget.
package androidwidget

// Bridge manages OAuth sessions, encrypted widget configuration, background refresh and Android integration.
//
//mygo:native
type Bridge interface {
	GetConfig() (string, error)
	SaveConfig(config string) error
	SaveAuthConfig(config string) error
	SchedulePeriodic() error
	GetState() (string, error)
	PublishState(state string) error
	PublishError(message string) error
	RefreshNow() error
	RequestPin() error
	OpenRemote(url string) error
	SaveSession(cookies string) error
	LoadSession() (string, error)
	ClearSession() error
	UpdateRemoteURL(url string) error
	GetDevices() (string, error)
	OpenExternal(url string) error
	GetAppVersion() (string, error)
	CacheDir() (string, error)
	InstallApk(path string) error
}
