package main

import (
	"log"

	"github.com/egoist/mygo"
)

func runAndroidApp() {
	app := mygo.App
	app.SetName("Kimi Glance")
	mygo.Bind(&AndroidService{})

	app.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "Kimi Glance",
			BackgroundColor: "#0B1120",
			URL:             "/",
		})
	})
	app.OnWindowAllClosed(func() {})
	app.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			mygo.NewWindow(mygo.WindowOptions{
				Title:           "Kimi Glance",
				BackgroundColor: "#0B1120",
				URL:             "/",
			})
		}
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
