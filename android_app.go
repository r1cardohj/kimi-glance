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
			BackgroundColor: "light-dark(#F3F5F9, #0E131C)",
			URL:             "/",
		})
	})
	app.OnWindowAllClosed(func() {})
	app.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			mygo.NewWindow(mygo.WindowOptions{
				Title:           "Kimi Glance",
				BackgroundColor: "light-dark(#F3F5F9, #0E131C)",
				URL:             "/",
			})
		}
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
