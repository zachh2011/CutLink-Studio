// Linux test harness only. No capture or input.
package main

func initPlatform()        {}
func release()             {}
func apply(event, string)  {}
func hold(bool)            {}
func openEditor() error    { return nil }
func editorState() string  { return "front" }
func showApp(string) error { return nil }
func alert(string)         {}
