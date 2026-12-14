package a

import (
	"testing"
	"time"
)

func TestA(t *testing.T) {
	t.Run("demo-spec/AC-01/pass", func(t *testing.T) {})
	t.Run("demo-spec/AC-02/problem", func(t *testing.T) { time.Sleep(3 * time.Second) })
}
