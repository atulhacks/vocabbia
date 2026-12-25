package bot

// What the tests look at from outside.
var (
	Guess  = guess
	Short  = short
	Long   = long
	Number = number
)

func Words() map[string]*words { return speaking }
