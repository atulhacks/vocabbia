// Written out, because browsers and our server do not agree on every name.
const NAMES: Record<string, string> = {
  hi: "Hindi",
  en: "English",
  bn: "Bengali",
  ta: "Tamil",
  te: "Telugu",
  mr: "Marathi",
  gu: "Gujarati",
  kn: "Kannada",
  ml: "Malayalam",
  pa: "Punjabi",
  or: "Odia",
  ur: "Urdu",
  ar: "Arabic",
  bg: "Bulgarian",
  cs: "Czech",
  da: "Danish",
  de: "German",
  el: "Greek",
  es: "Spanish",
  fi: "Finnish",
  fr: "French",
  he: "Hebrew",
  hr: "Croatian",
  hu: "Hungarian",
  id: "Indonesian",
  it: "Italian",
  ja: "Japanese",
  ka: "Georgian",
  ko: "Korean",
  ms: "Malay",
  nl: "Dutch",
  no: "Norwegian",
  pl: "Polish",
  pt: "Portuguese",
  ro: "Romanian",
  ru: "Russian",
  sk: "Slovak",
  sv: "Swedish",
  th: "Thai",
  tl: "Filipino",
  tr: "Turkish",
  uk: "Ukrainian",
  vi: "Vietnamese",
  zh: "Chinese",
};
export const languageName = (code: string) => NAMES[code] ?? code;

/** Every language a voice can speak. Indian languages come first. */
export const spoken = Object.entries(NAMES).map(([code, name]) => ({ code, name }));
/** Every language a recording can be written down in. */
export const heard = spoken.filter((l) => l.code !== "or");

const SCRIPTS: [RegExp, string[]][] = [
  [/\p{Script=Devanagari}/u, ["hi", "mr"]],
  [/\p{Script=Bengali}/u, ["bn"]],
  [/\p{Script=Tamil}/u, ["ta"]],
  [/\p{Script=Telugu}/u, ["te"]],
  [/\p{Script=Gujarati}/u, ["gu"]],
  [/\p{Script=Kannada}/u, ["kn"]],
  [/\p{Script=Malayalam}/u, ["ml"]],
  [/\p{Script=Gurmukhi}/u, ["pa"]],
  [/\p{Script=Oriya}/u, ["or"]],
  [/[ٹڈڑںےہ]/u, ["ur"]],
  [/\p{Script=Arabic}/u, ["ar", "ur"]],
  [/\p{Script=Hebrew}/u, ["he"]],
  [/\p{Script=Greek}/u, ["el"]],
  [/\p{Script=Georgian}/u, ["ka"]],
  [/\p{Script=Thai}/u, ["th"]],
  [/\p{Script=Hangul}/u, ["ko"]],
  [/[\p{Script=Hiragana}\p{Script=Katakana}]/u, ["ja"]],
  [/\p{Script=Han}/u, ["zh", "ja"]],
  [/\p{Script=Cyrillic}/u, ["ru", "uk", "bg"]],
];
const LATIN = "en da de es fi fr cs hr hu id it ms nl no pl pt ro sk sv tl tr vi".split(" ");

/** The language some text is probably in, preferring the voice's own when the letters allow it. */
export function guess(text: string, own: string): string {
  for (const [letters, languages] of SCRIPTS)
    if (letters.test(text)) return languages.includes(own) ? own : (languages[0] as string);
  if (/\p{Script=Latin}/u.test(text)) return LATIN.includes(own) ? own : "en";
  return own;
}

/** People see letters, not bytes, so one letter costs one credit in every alphabet. */
export const count = (text: string) => [...text.trim()].length;
export const number = (n: number) => n.toLocaleString("en-IN");
export const clock = (seconds: number) =>
  `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, "0")}`;
