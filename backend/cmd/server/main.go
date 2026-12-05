// Command server — точка входа бэкенда. HTTP-слой ещё не написан, сервер ничего не поднимает.
package main

import (
	"fmt"
)

func main() {
	s := "gopher"
	fmt.Printf("Hello and welcome, %s!\n", s)

	for i := 1; i <= 5; i++ {
		fmt.Println("i =", 100/i)
	}
}
