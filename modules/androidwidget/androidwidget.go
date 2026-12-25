// Package androidwidget connects the Android companion UI to the native widget.
package androidwidget

// Bridge manages OAuth sessions, encrypted widget configuration, background refresh and Android integration.
//
//mygo:native
type Bridge interface {
	GetConfig() (string, error)
	SaveConfig(config string) error
	GetState() (string, error)
	RefreshNow() error
	RequestPin() error
	OpenRemote(url string) error
	StartLogin(region string) (string, error)
	PollLogin() (string, error)
	CancelLogin() error
	Logout() error
	GetDevices() (string, error)
	SelectDevice(deviceId string) error
	OpenExternal(url string) error
}
