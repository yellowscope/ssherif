package credentials

import (
	"fmt"
	"os"

	"golang.org/x/term"
)

func PromptHidden(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	data, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func PromptTwice(firstPrompt, secondPrompt string) (string, error) {
	first, err := PromptHidden(firstPrompt)
	if err != nil {
		return "", err
	}
	second, err := PromptHidden(secondPrompt)
	if err != nil {
		return "", err
	}
	if first != second {
		return "", fmt.Errorf("secrets do not match")
	}
	return first, nil
}
