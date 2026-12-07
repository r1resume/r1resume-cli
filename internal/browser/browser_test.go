package browser

import "testing"

func TestBrowserCloseBeforeStart(t *testing.T) {
	session := &Browser{}
	err := session.Close()
	if err != nil {
		t.Fatal(err)
	}
	err = session.Close()
	if err != nil {
		t.Fatalf("repeated close: %v", err)
	}
}

func TestBrowserNewPageBeforeStart(t *testing.T) {
	session := &Browser{}
	_, err := session.NewPage()
	if err == nil {
		t.Fatal("unstarted browser accepted a new page")
	}
}
