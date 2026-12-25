package bot

import (
	"fmt"
	"time"
	_ "time/tzdata" // So dates are right in any container.
)

// words is everything the bot says in one language. A test checks that no language misses any.
// %s and %d are filled in, in the same order in every language.
type words struct {
	Code       string
	About      string // shown before someone presses Start
	AboutShort string
	Commands   [][2]string
	Months     [12]string
	Menu       [6]string // the buttons under the message box, in the order of menuCommands

	Hello, TypeHere, StyleButton, ProfileButton, Words, Again, NothingToRead string
	Style, Volume, Model, SendAs, AsVoice, AsFile, Clean, CleanOn, CleanOff  string
	Sample, SampleText, Reset, AskReset, YesReset, Saved, Auto, BadNumber    string
	PickFeeling, PickSpeed, PickVolume, PickTalk, PickModel, MoreFeelings    string
	WordsAbout, NoWords, TeachWord, TypeWords, BadWord, HardWord, WordSaved  string
	WordCard, HearWord, WordGone                                             string
	Share, AskShare, YesShare, Sharing, SendFriend, StopShare, ShareText     string
	SharedLater, SharedGone, Offered, TakeVoice, SharedVoices, TabShared     string
	NoShared, SharedWithYou, Leave                                           string
	Accents, PickAccent, Teaching, OwnAccent, AlsoSpeaks, MoreAccents        string
	Everyone, Women, Men, Neutral, MadeOn                                    string
	Profile, ProfileNoPlan, Usage, UsageAbout, Website, Month, Week          string
	Subtitles, SubtitlesAbout                                                string

	Home, Welcome, NoVoice, SendWords              string
	Voices, Clone, History, PlanButton, HelpButton string
	ChoosePlan, HaveCode, Examples, OtherWords     string
	HomeButton, Back, Cancel, TryAgain, NoThanks   string

	LongText, GoAhead, Working, Said, OnlyWords, SendAgain, TooLate         string
	OtherVoice, Speed, Feeling, File, Plain, OnlyEnglish, EnglishVoice      string
	Speeds, Feelings                                                        map[string]string
	ScriptWaiting, ScriptMaking, ScriptDone, ScriptTooBig, NotText, Check   string
	WhatWithIt, WriteIn, WriteOther, CloneThis, Listening, HeardNothing     string
	ReadAloud, SayAgain, Play, Remove, Removed, Undo, Older, Newest         string
	MadeBefore, NothingYet, NoTitle, StillMaking, DidNotWork, HeardExamples string

	AllVoices, YourVoices, YourFavourites, Found, TapVoice                      string
	TabAll, TabMine, TabFavourites, Search, Language, VoiceLanguage, TypeSearch string
	NoOwnVoices, NoFavourites, NoneFound, NoSample, Listen, UseVoice, Using     string
	LastText, Favourite, Unfavourite, Starred, Unstarred, Rename, TypeName      string
	Delete, AskDelete, YesDelete, KeepIt, Deleted, MyVoices                     string

	Step, CloneClip, Passage, NeedVoice, UseButtons, ClipLength, CloneLanguage string
	MoreLanguages, WhoseVoice, Mine, Theirs, SpeakerName                       string
	ConsentMine, ConsentOther, Agree, NameIt, VoiceOf, Cloning, CloneReady     string

	Plan, Renews, Ends, PlansIntro, ChangePlan, Offer, Full, OnWebsite       string
	Bill, BillAbout, Pay, PlanOpen, Renewed, PaidTwice, NoStars, OldBill     string
	Stop, AskStop, YesStop, GoOn, RefundTest, Refunded                       string
	TypeCode, WrongCode, KeepCode, HavePlan, SoldOut, NotOnSale, PayHelp     string
	PayHelpWho, Terms, Help, TryNow, WhichWords                              string
	Tips                                                                     []tip
	NoPlan, NoCredits, Refill, Busy, Asleep, VoicesFull, BadAudio, TooLong   string
	Gone, VoiceGone, CannotSay, AlreadyDone, TooBig, NotSent, Broken, Paused string
}

type tip struct{ Name, Text, Try string }

func (w *words) home() button   { return press(w.HomeButton, "home") }
func (w *words) cancel() button { return press(w.Cancel, "home") }

var india = func() *time.Location {
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		return time.UTC
	}
	return zone
}()

func (w *words) day(t time.Time) string {
	t = t.In(india)
	return fmt.Sprintf("%d %s", t.Day(), w.Months[t.Month()-1])
}

// statement is what someone agrees to. It must match ConsentStatement in the core package, which
// stores the words each person agreed to.
const statement = "I am the person speaking in this recording, or I have their clear permission. " +
	"I agree to Vocabbia making a copy of this voice, and I will not use it to deceive or harm anyone."

var speaking = map[string]*words{"en": english, "hi": hindi}

var english = &words{
	Code:       "en",
	About:      "Send me any words and I'll say them out loud.\n\nPick from a thousand voices, or teach me your own with one voice message.",
	AboutShort: "Turns your words into voice. Can learn yours, too.",
	Commands: [][2]string{
		{"start", "🏠 Home"}, {"voices", "🎭 Choose a voice"}, {"style", "🎛 Feeling, speed, language and more"}, {"clone", "➕ Copy your voice"}, {"words", "📖 Teach me names and brands"}, {"history", "🕘 Things you made"}, {"profile", "👤 You and your credits"}, {"usage", "📊 What you used"},
		{"plan", "⭐ Your plan"}, {"language", "🌐 English or हिन्दी"}, {"help", "❓ Help"}, {"paysupport", "💬 Help with a payment"}, {"terms", "📄 The rules"},
	},
	Months: [12]string{"January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"},
	Menu:   [6]string{"🎭 Voices", "🎛 Style", "🕘 History", "🏠 Home", "👤 Profile", "❓ Help"},
	Hello:  "👋 Hi %s!", TypeHere: "Type anything to hear it…", StyleButton: "🎛 Style", ProfileButton: "👤 Profile", Words: "📖 My words", Again: "🔁 Again",
	NothingToRead: "There's nothing to read in that. I skip links and emoji. You can change that in 🎛 Style.",
	Style:         "🎛 <b>Style</b>\nHow I sound when I speak for you.\n\n🎭 Voice: <b>%s</b>\n😊 Feeling: <b>%s</b>\n⏩ Speed: <b>%s</b>\n🔊 Volume: <b>%s</b>\n🌐 Language: <b>%s</b>\n🧠 Model: <b>%s</b>\n📦 Send as: <b>%s</b>\n🧹 Links and emoji: <b>%s</b>",
	Volume:        "🔊 Volume", Model: "🧠 Model", SendAs: "📦 Voice or file", AsVoice: "voice message", AsFile: "MP3 file", Clean: "🧹 Links and emoji", CleanOn: "skipped", CleanOff: "read out",
	Sample: "▶️ Hear it", SampleText: "Hi, I'm %s. This is how I sound right now.", Reset: "↺ Back to normal", AskReset: "Set feeling, speed, volume, language and model back to normal? Your voice and your words stay.", YesReset: "Yes, back to normal",
	Saved: "Saved", Auto: "🤖 Automatic", BadNumber: "I can't use “%s”. Speed goes from 0.6 to 1.5, and volume from 0.5 to 2.",
	PickFeeling: "😊 <b>Feeling</b>\nNow: <b>%s</b>\n\nFeelings work with English words. Without one, I follow the mood of what you wrote.",
	PickSpeed:   "⏩ <b>Speed</b>\nNow: <b>%s</b>\n\nFor an exact one, send /speed 1.15", PickVolume: "🔊 <b>Volume</b>\nNow: <b>%s</b>\n\nFor an exact one, send /volume 1.3",
	PickTalk:  "🌐 <b>Language</b>\nNow: <b>%s</b>\n\nAutomatic looks at your words, and knows Hindi written in English letters too. Pick one to always use it.",
	PickModel: "🧠 <b>Model</b>\nNow: <b>%s</b>\n\n<b>3.6</b> is the newest, with the most natural speech and all 44 languages.\n<b>3.5</b> and <b>3</b> sound a little different. They don't speak Odia or Urdu.", MoreFeelings: "➕ All feelings",
	WordsAbout: "📖 <b>My words</b>\nTeach me how to say names and brands. I use them everywhere, on the website too.", NoWords: "You haven't taught me any yet.", TeachWord: "➕ Teach a word",
	TypeWords: "Type the word, then <b>=</b>, then how it sounds:\n\n<code>Nguyen = win</code>\n<code>Vocabbia = vo-KAB-ia</code>\n\nYou can send many at once, one on each line.",
	BadWord:   "I didn't understand “%s”. Write it like <code>Nguyen = win</code>.", HardWord: "I can't say one of those. Write it the way it sounds, like <code>vo-KAB-ia</code>.", WordSaved: "Learned it! I'll say <b>%s</b> like “%s”.",
	WordCard: "<b>%s</b>\nI say it like “%s”.", HearWord: "▶️ Hear it (%s credits)", WordGone: "Forgotten",
	Share: "🔗 Share", AskShare: "🔗 <b>Share this voice</b>\n\nAnyone you give the link can speak with this voice, using their own credits. They can't change it or hear what you made, and you can take it back any time.\n\nDid the speaker say yes to other people using their voice?", YesShare: "✅ Yes, make a link",
	Sharing: "🔗 <b>This voice is shared</b>\n\n%s\n\nPeople who added it: <b>%d</b>", SendFriend: "📤 Send to a friend", StopShare: "✖️ Take it back", ShareText: "Try my voice in Vocabbia!",
	SharedLater: "Someone shared a voice with you! I'll keep it here until your plan is open.", SharedGone: "This link doesn't work any more. Ask for a new one.",
	Offered: "🎁 %s shared a voice with you: <b>%s</b>, %s.", TakeVoice: "✅ Add it to my voices", SharedVoices: "<b>Voices people shared with you</b>", TabShared: "🔗",
	NoShared: "None yet. When someone sends you a link to their voice, it appears here.", SharedWithYou: "🔗 Someone shared this voice with you.", Leave: "✖️ Remove from my voices",
	Accents: "🌍 Accents", PickAccent: "🌍 <b>Teach %s an accent</b>\n\nThe voice stays the same, and also sounds like it grew up there. A voice can have ten.", Teaching: "🌍 Learning the accent…",
	OwnAccent: "🗣 Own accent", AlsoSpeaks: "🌍 Also like a native", MoreAccents: "+%d accents",
	Everyone: "👥 Everyone", Women: "👩 Women", Men: "👨 Men", Neutral: "🧑 Neutral", MadeOn: "Made on %s",
	Profile:       "👤 <b>%s</b>\nWith us since %s\n\n⭐ <b>%s</b> plan\n%s\n%s credits left, new ones on %s\n\n🔊 Clips made: <b>%s</b>\n🔤 Letters spoken: <b>%s</b>\n📝 Minutes written down: <b>%s</b>\n🎭 Your own voices: <b>%d</b> of %d\n\n🎛 Now: %s",
	ProfileNoPlan: "👤 <b>%s</b>\nWith us since %s\n\nYou don't have a plan right now.", Usage: "📊 Usage", UsageAbout: "📊 <b>The last %s days</b>\n%s credits, %s clips", Website: "Website", Month: "30 days", Week: "7 days",
	Subtitles: "🎬 Subtitles", SubtitlesAbout: "Add this file to your video, and the words appear as they are said.",

	Home:      "Hi %s! <b>Send me any words and I'll say them.</b>\n\n🎭 Voice: %s%s\n🎟 Credits: %s",
	Welcome:   "Hi %s! I'm Bia. I turn your words into voice.\n\n<b>Pick a plan or type your code to start.</b>",
	NoVoice:   "I'll pick one for you",
	SendWords: "Now send me any words and I'll say them.",
	Voices:    "🎭 Voices", Clone: "➕ Copy a voice", History: "🕘 Made before", PlanButton: "⭐ My plan", HelpButton: "❓ Help",
	ChoosePlan: "⭐ See plans", HaveCode: "🔑 I have a code", Examples: "▶️ Hear examples", OtherWords: "🌐 हिन्दी",
	HomeButton: "🏠 Home", Back: "↩️ Back", Cancel: "✖️ Cancel", TryAgain: "🔁 Try again", NoThanks: "No, thanks",

	LongText: "This uses <b>%s</b> of your %s credits. Shall I say it?", GoAhead: "🔊 Yes, say it", Working: "🎙 Saying it now…",
	Said: "<b>%s</b>\n%s credits used", OnlyWords: "I understand words and voice messages. Send me one of those!",
	SendAgain: "I can't find that message any more. Please send it again.", TooLate: "That was a while ago, so I stopped waiting. Let's start again!",
	OtherVoice: "🎭 Other voice", Speed: "⏩ Speed", Feeling: "😊 Feeling", File: "⬇️ File", Plain: "🙂 Normal",
	OnlyEnglish: "Feelings only work with English words for now.", EnglishVoice: "🎭 Pick an English voice",
	Speeds: map[string]string{"slow": "🐢 Slow", "normal": "🚶 Normal", "fast": "🐇 Fast"},
	Feelings: map[string]string{
		"happy":         "😄 Happy",
		"excited":       "🤩 Excited",
		"calm":          "😌 Calm",
		"sad":           "😢 Sad",
		"angry":         "😠 Angry",
		"surprised":     "😮 Surprised",
		"curious":       "🤔 Curious",
		"scared":        "😨 Scared",
		"sympathetic":   "🤗 Sympathetic",
		"confident":     "😎 Confident",
		"sarcastic":     "🙃 Sarcastic",
		"determined":    "💪 Determined",
		"enthusiastic":  "🙌 Enthusiastic",
		"elated":        "🥳 Elated",
		"euphoric":      "🌟 Euphoric",
		"triumphant":    "🏆 Triumphant",
		"amazed":        "😲 Amazed",
		"flirtatious":   "😉 Flirtatious",
		"content":       "😊 Content",
		"peaceful":      "🕊 Peaceful",
		"serene":        "🌿 Serene",
		"grateful":      "🙏 Grateful",
		"affectionate":  "🥰 Affectionate",
		"trust":         "🤝 Trust",
		"anticipation":  "⏳ Anticipation",
		"mysterious":    "🕵 Mysterious",
		"mad":           "😡 Mad",
		"outraged":      "🤬 Outraged",
		"frustrated":    "😤 Frustrated",
		"agitated":      "😣 Agitated",
		"threatened":    "😰 Threatened",
		"disgusted":     "🤢 Disgusted",
		"contempt":      "😒 Contempt",
		"envious":       "😏 Envious",
		"ironic":        "🙄 Ironic",
		"dejected":      "😞 Dejected",
		"melancholic":   "🌧 Melancholic",
		"disappointed":  "😔 Disappointed",
		"hurt":          "💔 Hurt",
		"guilty":        "😳 Guilty",
		"bored":         "🥱 Bored",
		"tired":         "😴 Tired",
		"rejected":      "🚪 Rejected",
		"nostalgic":     "📻 Nostalgic",
		"wistful":       "🍂 Wistful",
		"apologetic":    "🙇 Apologetic",
		"hesitant":      "😶 Hesitant",
		"insecure":      "🫣 Insecure",
		"confused":      "😵 Confused",
		"resigned":      "😑 Resigned",
		"anxious":       "😟 Anxious",
		"panicked":      "😱 Panicked",
		"alarmed":       "🚨 Alarmed",
		"proud":         "🦁 Proud",
		"distant":       "🌫 Distant",
		"skeptical":     "🧐 Skeptical",
		"contemplative": "💭 Contemplative",
		"neutral":       "😐 Neutral",
	},

	ScriptWaiting: "⏳ Your story is next in line…", ScriptMaking: "🎙 Reading your story…\n%s", ScriptDone: "All done! %s credits used.",
	ScriptTooBig: "That file is too big for me. Please split it into smaller ones.", NotText: "I can't read that file. Please save it as plain text (.txt).", Check: "🔄 Is it ready?",
	WhatWithIt: "I got your recording! What shall I do with it?\n\nWriting it down uses %s credits.", WriteIn: "📝 Write it in %s", WriteOther: "🌐 Another language",
	CloneThis: "➕ Copy this voice", Listening: "👂 Listening…", HeardNothing: "I couldn't hear any words in that. Try again somewhere quieter?",
	ReadAloud: "🔊 Read it aloud", SayAgain: "🔁 Say it again", Play: "▶️ Play", Remove: "🗑 Remove", Removed: "Removed. You can bring it back for one day.", Undo: "↩️ Bring it back",
	Older: "Older ▶", Newest: "⏮ Newest", MadeBefore: "<b>Things you made</b>\nTap one to open it.", NothingYet: "Nothing here yet. Send me some words to make your first one!",
	NoTitle: "No words", StillMaking: "I'm still working on this one.", DidNotWork: "This one didn't work, and it cost you nothing.",
	HeardExamples: "Which one did you like? There are lots more.",

	AllVoices: "<b>Voices in %s</b>", YourVoices: "<b>Your own voices</b>", YourFavourites: "<b>Your favourites</b>", Found: "<b>Voices for “%s”</b>",
	TapVoice: "Tap a name to hear it or use it.", TabAll: "All", TabMine: "Yours", TabFavourites: "⭐", Search: "🔎 Search", Language: "🌐 Language",
	VoiceLanguage: "Which language should the voice speak?", TypeSearch: "What kind of voice? Type a name or a word, like <b>calm</b> or <b>story</b>.",
	NoOwnVoices: "You don't have one yet. Copy your voice with one voice message!", NoFavourites: "None yet. Open a voice and tap ☆ to keep it here.", NoneFound: "Nothing here. Try another word or language.",
	NoSample: "There's nothing to hear yet. Use this voice and send me some words!", Listen: "▶️ Listen", UseVoice: "✅ Use this voice", Using: "<b>%s</b> will speak for you.",
	LastText: "🔁 Say my last words (%s credits)", Favourite: "☆ Favourite", Unfavourite: "★ Favourite", Starred: "Saved to your favourites", Unstarred: "Removed from your favourites",
	Rename: "✏️ Rename", TypeName: "What should I call it? Type a name.", Delete: "🗑 Delete", AskDelete: "Delete <b>%s</b>? This can't be undone.",
	YesDelete: "Yes, delete", KeepIt: "No, keep it", Deleted: "The voice is deleted.", MyVoices: "🎭 Your voices",

	Step: "<b>Step %d of %d</b>", CloneClip: "Hold 🎤 and read this out loud, somewhere quiet. Talk for 10 to 60 seconds.\n\n<i>%s</i>",
	Passage:   "The morning market opens before the sun does. Someone is stacking oranges, someone is singing, and the tea is already too hot to drink. I like it best when it rains a little, and everybody runs, laughing, for the same small roof.",
	NeedVoice: "I need a voice message for this. Hold 🎤 and talk!", UseButtons: "Please tap one of the buttons above.",
	ClipLength: "That was %d seconds. I need between %d and %d. Try once more!", CloneLanguage: "Which language did you hear in the recording?",
	MoreLanguages: "🌐 More languages", WhoseVoice: "Whose voice is it?", Mine: "🙋 Mine", Theirs: "🤝 Someone who said yes", SpeakerName: "What's their name? Type it here.",
	ConsentMine:  "Do you agree?\n\n<i>“" + statement + "”</i>",
	ConsentOther: "This is %s's voice. Did they say yes to this?\n\n<i>“" + statement + "”</i>",
	Agree:        "✅ Yes, I agree", NameIt: "Last one! What should I call this voice? Type a name, or tap this one:", VoiceOf: "%s's voice",
	Cloning: "✨ Learning the voice…", CloneReady: "🎉 <b>%s</b> is ready!",

	Plan: "⭐ <b>%s</b>\n\n%s\n%s credits left\n%s", Renews: "New credits come on %s", Ends: "Ends on %s",
	PlansIntro: "<b>Pick a plan</b>\nOne letter is one credit. New credits come every 30 days.\n", ChangePlan: "<b>Change your plan</b>\nCredits you have left come with you.",
	Offer: "\n<b>%s</b>\n%s credits, %d copied voices", Full: "(full right now)", OnWebsite: "You pay for this plan on the Vocabbia website, so change it there.",
	Bill: "<b>%s</b> costs %s Stars every 30 days.\n\nIt renews by itself. You can stop it any time in ⭐ My plan.", BillAbout: "Turn words into voice for 30 days. Renews until you stop it.", Pay: "⭐ Pay %s Stars",
	PlanOpen: "🎉 Your <b>%s</b> plan is open! You have %s credits.\n\n<b>Send me any words and I'll say them.</b>", Renewed: "⭐ Your <b>%s</b> plan has a new month. You have %s credits.",
	PaidTwice: "You already had this, so I sent your Stars back.", NoStars: "Your plan couldn't renew, because there weren't enough Stars. Add some Stars, and Telegram will try again.",
	OldBill: "This bill is too old. Open My plan in the bot to get a new one.",
	Stop:    "✖️ Stop renewing", AskStop: "Stop your plan? Everything keeps working until %s, and you won't pay again.", YesStop: "Yes, stop it", GoOn: "▶️ Keep my plan going",
	RefundTest: "↩️ Take back this test payment", Refunded: "Your Stars are on their way back, and the plan is closed.",
	TypeCode: "Type your code. It looks like <b>VOC-K7QM-2XRT-9HBD</b>.", WrongCode: "That code doesn't work. Check it for mistakes and type it again.", KeepCode: "You already have a plan. Keep your code for when it ends!",
	HavePlan: "You already have a plan. Stop that one first, then pick a new one.", SoldOut: "This plan is full right now. Try a smaller one, or come back soon.",
	NotOnSale: "Plans aren't on sale here yet. If you have a code, you can start right away!",
	PayHelp:   "<b>Help with a payment</b>\n\nTo stop paying, open ⭐ My plan and tap Stop renewing. Payments made on the website are changed there.", PayHelpWho: "For anything else, write to @%s and say what happened.",
	Terms:      "<b>The rules</b>\n\n1. Only copy a voice if its owner said yes.\n2. Don't use voices to trick or hurt anyone.\n3. Plans renew every 30 days until you stop them. Credits last until the plan renews.\n4. You must be 18 or older to have an account.\n\nNeed help with a payment? /paysupport",
	Help:       "<b>What would you like to do?</b>",
	TryNow:     "👉 Try it now",
	WhichWords: "Which language should I use for my messages?",
	Tips: []tip{
		{"🗣 Make me talk", "Just type something and send it. I'll send it back as a voice message.\n\nOne letter costs one credit.", ""},
		{"🎭 Change the voice", "Tap a name to hear it. When you like one, tap <b>Use this voice</b>.", "list:a..0"},
		{"➕ Copy your voice", "Send me one voice message and I'll learn to talk like you.", "clone"},
		{"📝 Write it down", "Send me a voice message, and I'll turn it into words you can copy.", ""},
		{"😊 Fast, slow, happy", "Under everything I say there are buttons for speed and feeling. I'll say it again that way.", ""},
		{"⏸ Pause and laugh", "Write <b>(pause)</b> or <b>(pause 3)</b> where I should wait, <b>(laugh)</b> where I should laugh, and <b>(spell ABC)</b> to say letters one by one.", ""},
		{"📖 Teach me a name", "Tell me how to say names and brands, and I'll always say them right.", "dict:0"},
		{"🔗 Share your voice", "Open one of your own voices and tap <b>Share</b>. Your friends can then speak with it.", "list:m"},
		{"📖 Read a long story", "Save it as a .txt file and send it to me. I'll read the whole thing.", ""},
	},

	NoPlan: "You need a plan for this.", NoCredits: "This needs %s credits and you have %s.", Refill: "New ones come on %s.",
	Busy: "Lots of people are talking right now! Try again in a moment.", Asleep: "I lost my voice for a moment. Please try again soon. It didn't cost you anything.",
	VoicesFull: "Your plan has room for %d of your own voices, and they're all used. Delete one to make space.", BadAudio: "I couldn't use that recording. Try a clear voice message, somewhere quiet.",
	TooLong: "That's %s letters, and I can do %s at most. Please make it shorter.", Gone: "I can't find that any more.", VoiceGone: "That voice isn't here any more. Pick another one?",
	CannotSay: "This voice can't say that. Try other words or another voice.", AlreadyDone: "That's already done.", TooBig: "That's too big to send in Telegram. You can get it from the Library on the Vocabbia website.",
	NotSent: "I made it, but I couldn't send it. It's in 🕘 Made before.", Broken: "Something went wrong. Please try again.", Paused: "Your account is paused. Please contact support.",
}

var hindi = &words{
	Code:       "hi",
	About:      "मुझे कुछ भी लिखकर भेजिए, मैं उसे बोलकर सुनाऊँगी।\n\nहज़ार आवाज़ों में से चुनिए, या एक वॉइस मैसेज से मुझे अपनी आवाज़ सिखाइए।",
	AboutShort: "आपके शब्दों को आवाज़ देती हूँ। आपकी आवाज़ भी सीख सकती हूँ।",
	Commands: [][2]string{
		{"start", "🏠 होम"}, {"voices", "🎭 आवाज़ चुनिए"}, {"style", "🎛 भाव, रफ़्तार, भाषा और बहुत कुछ"}, {"clone", "➕ अपनी आवाज़ सिखाइए"}, {"words", "📖 नाम और ब्रांड बोलना सिखाइए"}, {"history", "🕘 पहले बनाया हुआ"}, {"profile", "👤 आप और आपके क्रेडिट"}, {"usage", "📊 आपका इस्तेमाल"},
		{"plan", "⭐ आपका प्लान"}, {"language", "🌐 हिन्दी या English"}, {"help", "❓ मदद"}, {"paysupport", "💬 पेमेंट में मदद"}, {"terms", "📄 नियम"},
	},
	Months: [12]string{"जनवरी", "फ़रवरी", "मार्च", "अप्रैल", "मई", "जून", "जुलाई", "अगस्त", "सितंबर", "अक्टूबर", "नवंबर", "दिसंबर"},
	Menu:   [6]string{"🎭 आवाज़ें", "🎛 अंदाज़", "🕘 इतिहास", "🏠 होम", "👤 प्रोफ़ाइल", "❓ मदद"},
	Hello:  "👋 नमस्ते %s!", TypeHere: "कुछ भी लिखिए और सुनिए…", StyleButton: "🎛 अंदाज़", ProfileButton: "👤 प्रोफ़ाइल", Words: "📖 मेरे शब्द", Again: "🔁 फिर से",
	NothingToRead: "इसमें पढ़ने लायक कुछ नहीं है। मैं लिंक और इमोजी छोड़ देती हूँ। इसे 🎛 अंदाज़ में बदल सकते हैं।",
	Style:         "🎛 <b>अंदाज़</b>\nआपके लिए मैं कैसे बोलती हूँ।\n\n🎭 आवाज़: <b>%s</b>\n😊 भाव: <b>%s</b>\n⏩ रफ़्तार: <b>%s</b>\n🔊 ऊँचाई: <b>%s</b>\n🌐 भाषा: <b>%s</b>\n🧠 मॉडल: <b>%s</b>\n📦 कैसे भेजूँ: <b>%s</b>\n🧹 लिंक और इमोजी: <b>%s</b>",
	Volume:        "🔊 ऊँचाई", Model: "🧠 मॉडल", SendAs: "📦 वॉइस या फ़ाइल", AsVoice: "वॉइस मैसेज", AsFile: "MP3 फ़ाइल", Clean: "🧹 लिंक और इमोजी", CleanOn: "छोड़ देती हूँ", CleanOff: "पढ़ती हूँ",
	Sample: "▶️ सुनिए", SampleText: "नमस्ते, मैं %s हूँ। अभी मेरी आवाज़ ऐसी है।", Reset: "↺ पहले जैसा", AskReset: "भाव, रफ़्तार, ऊँचाई, भाषा और मॉडल पहले जैसे कर दूँ? आपकी आवाज़ और आपके शब्द वैसे ही रहेंगे।", YesReset: "हाँ, पहले जैसा कीजिए",
	Saved: "सेव हो गया", Auto: "🤖 अपने आप", BadNumber: "“%s” नहीं चलेगा। रफ़्तार 0.6 से 1.5 तक और ऊँचाई 0.5 से 2 तक होती है।",
	PickFeeling: "😊 <b>भाव</b>\nअभी: <b>%s</b>\n\nभाव अंग्रेज़ी शब्दों में काम करते हैं। कोई न चुनें तो मैं आपके शब्दों का मूड समझकर बोलती हूँ।",
	PickSpeed:   "⏩ <b>रफ़्तार</b>\nअभी: <b>%s</b>\n\nसटीक रफ़्तार के लिए /speed 1.15 भेजिए", PickVolume: "🔊 <b>ऊँचाई</b>\nअभी: <b>%s</b>\n\nसटीक ऊँचाई के लिए /volume 1.3 भेजिए",
	PickTalk:  "🌐 <b>भाषा</b>\nअभी: <b>%s</b>\n\n“अपने आप” आपके शब्द देखकर भाषा पहचानता है, अंग्रेज़ी अक्षरों में लिखी हिन्दी भी। हमेशा एक ही भाषा के लिए उसे चुनिए।",
	PickModel: "🧠 <b>मॉडल</b>\nअभी: <b>%s</b>\n\n<b>3.6</b> सबसे नया है, सबसे स्वाभाविक बोलता है और सभी 44 भाषाएँ जानता है।\n<b>3.5</b> और <b>3</b> थोड़े अलग सुनाई देते हैं। वे ओड़िया और उर्दू नहीं बोलते।", MoreFeelings: "➕ सभी भाव",
	WordsAbout: "📖 <b>मेरे शब्द</b>\nमुझे सिखाइए कि नाम और ब्रांड कैसे बोलने हैं। मैं इन्हें हर जगह इस्तेमाल करती हूँ, वेबसाइट पर भी।", NoWords: "अभी आपने कोई शब्द नहीं सिखाया।", TeachWord: "➕ शब्द सिखाइए",
	TypeWords: "पहले शब्द, फिर <b>=</b>, फिर वह कैसे सुनाई देता है:\n\n<code>Nguyen = win</code>\n<code>Vocabbia = vo-KAB-ia</code>\n\nएक साथ कई भेज सकते हैं, हर लाइन में एक।",
	BadWord:   "“%s” समझ नहीं आया। ऐसे लिखिए: <code>Nguyen = win</code>", HardWord: "इनमें से एक मैं नहीं बोल पा रही। जैसा सुनाई देता है वैसा लिखिए, जैसे <code>vo-KAB-ia</code>।", WordSaved: "सीख लिया! अब मैं <b>%s</b> को “%s” बोलूँगी।",
	WordCard: "<b>%s</b>\nमैं इसे “%s” बोलती हूँ।", HearWord: "▶️ सुनिए (%s क्रेडिट)", WordGone: "भूल गई",
	Share: "🔗 शेयर कीजिए", AskShare: "🔗 <b>यह आवाज़ शेयर कीजिए</b>\n\nजिसे आप लिंक देंगे, वह अपने क्रेडिट से इस आवाज़ में बोल सकेगा। वह इसे बदल नहीं सकता और आपका बनाया हुआ नहीं सुन सकता। आप इसे कभी भी वापस ले सकते हैं।\n\nक्या बोलने वाले ने दूसरों के इस्तेमाल के लिए हाँ कहा है?", YesShare: "✅ हाँ, लिंक बनाइए",
	Sharing: "🔗 <b>यह आवाज़ शेयर की हुई है</b>\n\n%s\n\nइतने लोगों ने जोड़ी: <b>%d</b>", SendFriend: "📤 दोस्त को भेजिए", StopShare: "✖️ वापस लीजिए", ShareText: "Vocabbia में मेरी आवाज़ आज़माइए!",
	SharedLater: "किसी ने आपके साथ एक आवाज़ शेयर की है! प्लान चालू होने तक मैं इसे संभालकर रखूँगी।", SharedGone: "यह लिंक अब काम नहीं करता। नया लिंक माँगिए।",
	Offered: "🎁 %s ने आपके साथ एक आवाज़ शेयर की है: <b>%s</b>, %s।", TakeVoice: "✅ मेरी आवाज़ों में जोड़िए", SharedVoices: "<b>आपके साथ शेयर की गई आवाज़ें</b>", TabShared: "🔗",
	NoShared: "अभी कोई नहीं है। जब कोई अपनी आवाज़ का लिंक भेजेगा, वह यहाँ दिखेगी।", SharedWithYou: "🔗 यह आवाज़ किसी ने आपके साथ शेयर की है।", Leave: "✖️ मेरी आवाज़ों से हटाइए",
	Accents: "🌍 लहजे", PickAccent: "🌍 <b>%s को नया लहजा सिखाइए</b>\n\nआवाज़ वही रहती है, पर ऐसे भी बोलती है जैसे वहीं पली-बढ़ी हो। एक आवाज़ के दस लहजे हो सकते हैं।", Teaching: "🌍 लहजा सीख रही हूँ…",
	OwnAccent: "🗣 अपना लहजा", AlsoSpeaks: "🌍 इनमें भी सहज", MoreAccents: "+%d लहजे",
	Everyone: "👥 सभी", Women: "👩 महिला", Men: "👨 पुरुष", Neutral: "🧑 सामान्य", MadeOn: "%s को बनाई",
	Profile:       "👤 <b>%s</b>\n%s से हमारे साथ\n\n⭐ <b>%s</b> प्लान\n%s\n%s क्रेडिट बचे हैं, नए %s को\n\n🔊 बनाए गए क्लिप: <b>%s</b>\n🔤 बोले गए अक्षर: <b>%s</b>\n📝 लिखे गए मिनट: <b>%s</b>\n🎭 आपकी अपनी आवाज़ें: <b>%d</b> / %d\n\n🎛 अभी: %s",
	ProfileNoPlan: "👤 <b>%s</b>\n%s से हमारे साथ\n\nअभी आपका कोई प्लान नहीं है।", Usage: "📊 इस्तेमाल", UsageAbout: "📊 <b>पिछले %s दिन</b>\n%s क्रेडिट, %s क्लिप", Website: "वेबसाइट", Month: "30 दिन", Week: "7 दिन",
	Subtitles: "🎬 सबटाइटल", SubtitlesAbout: "इस फ़ाइल को अपने वीडियो में जोड़िए, शब्द बोलने के साथ दिखेंगे।",

	Home:      "नमस्ते %s! <b>कुछ भी लिखकर भेजिए, मैं बोलकर सुनाऊँगी।</b>\n\n🎭 आवाज़: %s%s\n🎟 क्रेडिट: %s",
	Welcome:   "नमस्ते %s! मैं बिया हूँ। मैं आपके शब्दों को आवाज़ देती हूँ।\n\n<b>शुरू करने के लिए प्लान चुनिए या अपना कोड लिखिए।</b>",
	NoVoice:   "मैं आपके लिए चुन लूँगी",
	SendWords: "अब कुछ भी लिखकर भेजिए, मैं बोलकर सुनाऊँगी।",
	Voices:    "🎭 आवाज़ें", Clone: "➕ आवाज़ सिखाइए", History: "🕘 पहले बनाया हुआ", PlanButton: "⭐ मेरा प्लान", HelpButton: "❓ मदद",
	ChoosePlan: "⭐ प्लान देखिए", HaveCode: "🔑 मेरे पास कोड है", Examples: "▶️ नमूने सुनिए", OtherWords: "🌐 English",
	HomeButton: "🏠 होम", Back: "↩️ वापस", Cancel: "✖️ रद्द कीजिए", TryAgain: "🔁 फिर कोशिश कीजिए", NoThanks: "नहीं, रहने दीजिए",

	LongText: "इसमें <b>%s</b> क्रेडिट लगेंगे। आपके पास %s हैं। बोल दूँ?", GoAhead: "🔊 हाँ, बोलिए", Working: "🎙 बोल रही हूँ…",
	Said: "<b>%s</b>\n%s क्रेडिट लगे", OnlyWords: "मैं लिखे हुए शब्द और वॉइस मैसेज समझती हूँ। इनमें से कुछ भेजिए!",
	SendAgain: "वह मैसेज अब नहीं मिल रहा। कृपया फिर से भेजिए।", TooLate: "काफ़ी देर हो गई, इसलिए मैंने इंतज़ार बंद कर दिया। चलिए फिर से शुरू करते हैं!",
	OtherVoice: "🎭 दूसरी आवाज़", Speed: "⏩ रफ़्तार", Feeling: "😊 भाव", File: "⬇️ फ़ाइल", Plain: "🙂 सामान्य",
	OnlyEnglish: "भाव अभी सिर्फ़ अंग्रेज़ी शब्दों में काम करते हैं।", EnglishVoice: "🎭 अंग्रेज़ी आवाज़ चुनिए",
	Speeds: map[string]string{"slow": "🐢 धीरे", "normal": "🚶 सामान्य", "fast": "🐇 तेज़"},
	Feelings: map[string]string{
		"happy":         "😄 खुश",
		"excited":       "🤩 उत्साहित",
		"calm":          "😌 शांत",
		"sad":           "😢 उदास",
		"angry":         "😠 गुस्सा",
		"surprised":     "😮 हैरान",
		"curious":       "🤔 जिज्ञासु",
		"scared":        "😨 डरा हुआ",
		"sympathetic":   "🤗 हमदर्द",
		"confident":     "😎 आत्मविश्वासी",
		"sarcastic":     "🙃 व्यंग्य",
		"determined":    "💪 पक्का इरादा",
		"enthusiastic":  "🙌 जोशीला",
		"elated":        "🥳 बहुत खुश",
		"euphoric":      "🌟 आनंदित",
		"triumphant":    "🏆 विजयी",
		"amazed":        "😲 चकित",
		"flirtatious":   "😉 शरारती",
		"content":       "😊 संतुष्ट",
		"peaceful":      "🕊 शांतिमय",
		"serene":        "🌿 सुकून",
		"grateful":      "🙏 आभारी",
		"affectionate":  "🥰 स्नेही",
		"trust":         "🤝 भरोसा",
		"anticipation":  "⏳ इंतज़ार",
		"mysterious":    "🕵 रहस्यमय",
		"mad":           "😡 नाराज़",
		"outraged":      "🤬 आगबबूला",
		"frustrated":    "😤 झुंझलाया",
		"agitated":      "😣 बेचैन",
		"threatened":    "😰 सहमा हुआ",
		"disgusted":     "🤢 घृणा",
		"contempt":      "😒 तिरस्कार",
		"envious":       "😏 ईर्ष्या",
		"ironic":        "🙄 कटाक्ष",
		"dejected":      "😞 हताश",
		"melancholic":   "🌧 ग़मगीन",
		"disappointed":  "😔 निराश",
		"hurt":          "💔 आहत",
		"guilty":        "😳 दोषी",
		"bored":         "🥱 ऊबा हुआ",
		"tired":         "😴 थका हुआ",
		"rejected":      "🚪 ठुकराया",
		"nostalgic":     "📻 पुरानी यादें",
		"wistful":       "🍂 हसरत",
		"apologetic":    "🙇 माफ़ी",
		"hesitant":      "😶 हिचकिचाहट",
		"insecure":      "🫣 असुरक्षित",
		"confused":      "😵 उलझन",
		"resigned":      "😑 हार मान ली",
		"anxious":       "😟 चिंतित",
		"panicked":      "😱 घबराया",
		"alarmed":       "🚨 चौकन्ना",
		"proud":         "🦁 गर्व",
		"distant":       "🌫 दूर-दूर",
		"skeptical":     "🧐 शक",
		"contemplative": "💭 सोच में",
		"neutral":       "😐 तटस्थ",
	},

	ScriptWaiting: "⏳ अगली बारी आपकी कहानी की है…", ScriptMaking: "🎙 आपकी कहानी पढ़ रही हूँ…\n%s", ScriptDone: "हो गया! %s क्रेडिट लगे।",
	ScriptTooBig: "यह फ़ाइल बहुत बड़ी है। कृपया इसे छोटे हिस्सों में बाँटिए।", NotText: "मैं यह फ़ाइल नहीं पढ़ पा रही। इसे सादे टेक्स्ट (.txt) में सेव कीजिए।", Check: "🔄 क्या तैयार है?",
	WhatWithIt: "आपकी रिकॉर्डिंग मिल गई! इसका क्या करूँ?\n\nलिखने में %s क्रेडिट लगेंगे।", WriteIn: "📝 %s में लिखिए", WriteOther: "🌐 दूसरी भाषा",
	CloneThis: "➕ यह आवाज़ सीखिए", Listening: "👂 सुन रही हूँ…", HeardNothing: "इसमें कोई शब्द सुनाई नहीं दिए। किसी शांत जगह से फिर कोशिश करें?",
	ReadAloud: "🔊 बोलकर सुनाइए", SayAgain: "🔁 फिर से बोलिए", Play: "▶️ चलाइए", Remove: "🗑 हटाइए", Removed: "हटा दिया। एक दिन तक इसे वापस ला सकते हैं।", Undo: "↩️ वापस लाइए",
	Older: "और पुराने ▶", Newest: "⏮ सबसे नए", MadeBefore: "<b>आपने जो बनाया</b>\nखोलने के लिए किसी एक पर टैप कीजिए।", NothingYet: "यहाँ अभी कुछ नहीं है। कुछ लिखकर भेजिए और पहली आवाज़ बनाइए!",
	NoTitle: "कोई शब्द नहीं", StillMaking: "इस पर अभी काम चल रहा है।", DidNotWork: "यह नहीं बन पाया, और इसका कोई क्रेडिट नहीं लगा।",
	HeardExamples: "कौन सी आवाज़ अच्छी लगी? ऐसी और भी बहुत हैं।",

	AllVoices: "<b>%s की आवाज़ें</b>", YourVoices: "<b>आपकी अपनी आवाज़ें</b>", YourFavourites: "<b>आपकी पसंदीदा</b>", Found: "<b>“%s” के लिए आवाज़ें</b>",
	TapVoice: "सुनने या चुनने के लिए नाम पर टैप कीजिए।", TabAll: "सभी", TabMine: "आपकी", TabFavourites: "⭐", Search: "🔎 खोजिए", Language: "🌐 भाषा",
	VoiceLanguage: "आवाज़ कौन सी भाषा बोले?", TypeSearch: "कैसी आवाज़ चाहिए? कोई नाम या अंग्रेज़ी शब्द लिखिए, जैसे <b>calm</b> या <b>story</b>।",
	NoOwnVoices: "अभी आपकी कोई आवाज़ नहीं है। एक वॉइस मैसेज से अपनी आवाज़ सिखाइए!", NoFavourites: "अभी कोई नहीं है। कोई आवाज़ खोलकर ☆ पर टैप कीजिए।", NoneFound: "यहाँ कुछ नहीं मिला। दूसरा शब्द या भाषा आज़माइए।",
	NoSample: "अभी सुनने के लिए कुछ नहीं है। यह आवाज़ चुनिए और कुछ लिखकर भेजिए!", Listen: "▶️ सुनिए", UseVoice: "✅ यही आवाज़ चुनिए", Using: "अब <b>%s</b> की आवाज़ बोलेगी।",
	LastText: "🔁 पिछले शब्द बोलिए (%s क्रेडिट)", Favourite: "☆ पसंदीदा", Unfavourite: "★ पसंदीदा", Starred: "पसंदीदा में जोड़ दिया", Unstarred: "पसंदीदा से हटा दिया",
	Rename: "✏️ नाम बदलिए", TypeName: "इसका क्या नाम रखूँ? लिखकर भेजिए।", Delete: "🗑 मिटाइए", AskDelete: "<b>%s</b> को मिटा दूँ? यह वापस नहीं आएगी।",
	YesDelete: "हाँ, मिटाइए", KeepIt: "नहीं, रहने दीजिए", Deleted: "आवाज़ मिटा दी।", MyVoices: "🎭 आपकी आवाज़ें",

	Step: "<b>कदम %d / %d</b>", CloneClip: "किसी शांत जगह पर 🎤 दबाकर रखिए और इसे ज़ोर से पढ़िए। 10 से 60 सेकंड तक बोलिए।\n\n<i>%s</i>",
	Passage:   "सुबह का बाज़ार सूरज से पहले खुल जाता है। कोई संतरे सजा रहा है, कोई गुनगुना रहा है, और चाय इतनी गरम है कि पी नहीं जाती। मुझे सबसे अच्छा तब लगता है जब हल्की बारिश होती है, और सब हँसते हुए एक ही छोटी छत की ओर भागते हैं।",
	NeedVoice: "इसके लिए मुझे वॉइस मैसेज चाहिए। 🎤 दबाकर बोलिए!", UseButtons: "कृपया ऊपर दिए किसी बटन पर टैप कीजिए।",
	ClipLength: "यह %d सेकंड का था। मुझे %d से %d सेकंड चाहिए। एक बार फिर!", CloneLanguage: "रिकॉर्डिंग में कौन सी भाषा है?",
	MoreLanguages: "🌐 और भाषाएँ", WhoseVoice: "यह किसकी आवाज़ है?", Mine: "🙋 मेरी", Theirs: "🤝 किसी और की, जिसने हाँ कहा", SpeakerName: "उनका नाम क्या है? यहाँ लिखिए।",
	ConsentMine:  "क्या आप सहमत हैं? मतलब: यह आपकी आवाज़ है, Vocabbia इसकी नकल बना सकता है, और आप इससे किसी को धोखा या नुकसान नहीं देंगे।\n\n<i>“" + statement + "”</i>",
	ConsentOther: "यह %s की आवाज़ है। क्या उन्होंने इसके लिए हाँ कहा है? मतलब: Vocabbia इसकी नकल बना सकता है, और आप इससे किसी को धोखा या नुकसान नहीं देंगे।\n\n<i>“" + statement + "”</i>",
	Agree:        "✅ हाँ, सहमत हूँ", NameIt: "बस आख़िरी सवाल! इस आवाज़ का क्या नाम रखूँ? नाम लिखिए, या इस पर टैप कीजिए:", VoiceOf: "%s की आवाज़",
	Cloning: "✨ आवाज़ सीख रही हूँ…", CloneReady: "🎉 <b>%s</b> तैयार है!",

	Plan: "⭐ <b>%s</b>\n\n%s\n%s क्रेडिट बचे हैं\n%s", Renews: "नए क्रेडिट %s को आएँगे", Ends: "%s को ख़त्म होगा",
	PlansIntro: "<b>प्लान चुनिए</b>\nएक अक्षर का एक क्रेडिट। हर 30 दिन में नए क्रेडिट मिलते हैं।\n", ChangePlan: "<b>प्लान बदलिए</b>\nबचे हुए क्रेडिट साथ आएँगे।",
	Offer: "\n<b>%s</b>\n%s क्रेडिट, %d अपनी आवाज़ें", Full: "(अभी भरा हुआ है)", OnWebsite: "आप इस प्लान का पेमेंट Vocabbia की वेबसाइट पर करते हैं, इसलिए इसे वहीं बदलिए।",
	Bill: "<b>%s</b> के लिए हर 30 दिन में %s Stars लगते हैं।\n\nयह अपने आप चलता रहता है। ⭐ मेरा प्लान में जाकर कभी भी रोक सकते हैं।", BillAbout: "30 दिन तक शब्दों को आवाज़ दीजिए। जब तक आप न रोकें, चलता रहेगा।", Pay: "⭐ %s Stars दीजिए",
	PlanOpen: "🎉 आपका <b>%s</b> प्लान चालू हो गया! आपके पास %s क्रेडिट हैं।\n\n<b>कुछ भी लिखकर भेजिए, मैं बोलकर सुनाऊँगी।</b>", Renewed: "⭐ आपके <b>%s</b> प्लान का नया महीना शुरू हो गया। आपके पास %s क्रेडिट हैं।",
	PaidTwice: "यह आपके पास पहले से था, इसलिए मैंने आपके Stars लौटा दिए।", NoStars: "Stars कम थे, इसलिए आपका प्लान आगे नहीं बढ़ पाया। Stars जोड़िए, Telegram फिर कोशिश करेगा।",
	OldBill: "यह बिल पुराना हो गया है। नया बिल पाने के लिए बॉट में मेरा प्लान खोलिए।",
	Stop:    "✖️ आगे न बढ़ाइए", AskStop: "प्लान रोक दूँ? %s तक सब चलता रहेगा, और आगे कोई पेमेंट नहीं होगा।", YesStop: "हाँ, रोकिए", GoOn: "▶️ प्लान चलने दीजिए",
	RefundTest: "↩️ यह टेस्ट पेमेंट वापस लीजिए", Refunded: "आपके Stars वापस आ रहे हैं, और प्लान बंद हो गया है।",
	TypeCode: "अपना कोड लिखिए। वह ऐसा दिखता है: <b>VOC-K7QM-2XRT-9HBD</b>", WrongCode: "यह कोड काम नहीं कर रहा। ध्यान से देखकर फिर लिखिए।", KeepCode: "आपके पास पहले से प्लान है। यह कोड उसके ख़त्म होने तक संभालकर रखिए!",
	HavePlan: "आपके पास पहले से प्लान है। पहले उसे रोकिए, फिर नया चुनिए।", SoldOut: "यह प्लान अभी भरा हुआ है। छोटा प्लान चुनिए, या थोड़े दिन बाद आइए।",
	NotOnSale: "यहाँ प्लान की बिक्री अभी शुरू नहीं हुई है। अगर आपके पास कोड है, तो अभी शुरू कर सकते हैं!",
	PayHelp:   "<b>पेमेंट में मदद</b>\n\nपेमेंट रोकने के लिए ⭐ मेरा प्लान खोलिए और “आगे न बढ़ाइए” पर टैप कीजिए। वेबसाइट पर किया गया पेमेंट वहीं बदला जाता है।", PayHelpWho: "कुछ और हो तो @%s को लिखकर बताइए कि क्या हुआ।",
	Terms:      "<b>नियम</b>\n\n1. किसी की आवाज़ तभी सिखाइए जब उसने हाँ कहा हो।\n2. आवाज़ों से किसी को धोखा या नुकसान मत दीजिए।\n3. प्लान हर 30 दिन में आगे बढ़ता है, जब तक आप न रोकें। क्रेडिट अगले महीने की शुरुआत तक चलते हैं।\n4. अकाउंट के लिए उम्र 18 साल या ज़्यादा होनी चाहिए।\n\nपेमेंट में मदद चाहिए? /paysupport",
	Help:       "<b>आप क्या करना चाहते हैं?</b>",
	TryNow:     "👉 अभी आज़माइए",
	WhichWords: "मैं आपसे किस भाषा में बात करूँ?",
	Tips: []tip{
		{"🗣 मुझसे बुलवाइए", "बस कुछ लिखकर भेजिए। मैं उसे वॉइस मैसेज बनाकर भेजूँगी।\n\nएक अक्षर का एक क्रेडिट लगता है।", ""},
		{"🎭 आवाज़ बदलिए", "सुनने के लिए नाम पर टैप कीजिए। पसंद आए तो <b>यही आवाज़ चुनिए</b> पर टैप कीजिए।", "list:a..0"},
		{"➕ अपनी आवाज़ सिखाइए", "मुझे एक वॉइस मैसेज भेजिए, मैं आपकी तरह बोलना सीख जाऊँगी।", "clone"},
		{"📝 बोला हुआ लिखवाइए", "मुझे वॉइस मैसेज भेजिए, मैं उसे शब्दों में लिख दूँगी।", ""},
		{"😊 तेज़, धीरे, खुश", "मेरे हर मैसेज के नीचे रफ़्तार और भाव के बटन हैं। मैं उसी तरह फिर से बोल दूँगी।", ""},
		{"⏸ रुकिए और हँसिए", "जहाँ रुकना हो वहाँ <b>(pause)</b> या <b>(pause 3)</b> लिखिए, हँसी के लिए <b>(laugh)</b>, और अक्षर एक-एक करके बुलवाने के लिए <b>(spell ABC)</b>।", ""},
		{"📖 नाम सिखाइए", "मुझे बताइए कि नाम और ब्रांड कैसे बोलने हैं, मैं हमेशा सही बोलूँगी।", "dict:0"},
		{"🔗 अपनी आवाज़ शेयर कीजिए", "अपनी कोई आवाज़ खोलिए और <b>शेयर कीजिए</b> पर टैप कीजिए। फिर आपके दोस्त उसमें बोल सकेंगे।", "list:m"},
		{"📖 लंबी कहानी", "कहानी को .txt फ़ाइल में सेव करके भेजिए। मैं पूरी पढ़ दूँगी।", ""},
	},

	NoPlan: "इसके लिए प्लान चाहिए।", NoCredits: "इसमें %s क्रेडिट लगेंगे और आपके पास %s हैं।", Refill: "नए क्रेडिट %s को आएँगे।",
	Busy: "अभी बहुत लोग बोल रहे हैं! थोड़ी देर में फिर कोशिश कीजिए।", Asleep: "मेरी आवाज़ थोड़ी देर के लिए बैठ गई है। जल्दी ही फिर कोशिश कीजिए। आपका कोई क्रेडिट नहीं लगा।",
	VoicesFull: "आपके प्लान में %d अपनी आवाज़ों की जगह है, और वह भर गई है। जगह बनाने के लिए एक मिटाइए।", BadAudio: "यह रिकॉर्डिंग काम नहीं आई। किसी शांत जगह से साफ़ वॉइस मैसेज भेजिए।",
	TooLong: "इसमें %s अक्षर हैं, और मैं ज़्यादा से ज़्यादा %s बोल सकती हूँ। इसे छोटा कीजिए।", Gone: "यह अब नहीं मिल रहा।", VoiceGone: "वह आवाज़ अब यहाँ नहीं है। दूसरी चुनें?",
	CannotSay: "यह आवाज़ इसे नहीं बोल पा रही। दूसरे शब्द या दूसरी आवाज़ आज़माइए।", AlreadyDone: "यह पहले ही हो चुका है।", TooBig: "यह Telegram में भेजने के लिए बहुत बड़ा है। इसे Vocabbia की वेबसाइट की Library से ले सकते हैं।",
	NotSent: "बन तो गया, पर मैं भेज नहीं पाई। यह 🕘 पहले बनाया हुआ में है।", Broken: "कुछ गड़बड़ हो गई। कृपया फिर कोशिश कीजिए।", Paused: "आपका अकाउंट रुका हुआ है। कृपया मदद के लिए संपर्क कीजिए।",
}
