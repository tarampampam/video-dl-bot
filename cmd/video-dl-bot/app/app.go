package app

import (
	"context"
	"errors"
)

// App is the main CLI application struct.
type App struct{ name string }

// NewApp creates a new instance of the App with the given name.
func NewApp(name string) *App { return &App{name: name} }

// Run executes the application with the provided context and command-line arguments.
func (a *App) Run(ctx context.Context, args []string) error {
	return errors.New("not implemented yet")
}
