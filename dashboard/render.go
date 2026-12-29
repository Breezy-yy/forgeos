package main

import (
	"html/template"
	"net/http"
)

var indexTmpl = template.Must(template.ParseFS(webFS, "web/index.html"))
var loginTmpl = template.Must(template.ParseFS(webFS, "web/login.html"))

func renderIndex(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := indexTmpl.Execute(w, nil); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

func renderLogin(w http.ResponseWriter, csrf string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data := struct{ CSRF string }{CSRF: csrf}
	if err := loginTmpl.Execute(w, data); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}
