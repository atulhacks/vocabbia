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

const REGIONS = new Intl.DisplayNames("en", { type: "region" });
/** A language with where it is spoken like that: English (India). */
export const placeName = (locale: string) => {
  const [code = "", region] = locale.split("-");
  return region
    ? `${languageName(code)} (${region.length === 2 ? REGIONS.of(region) : region})`
    : languageName(code);
};
export const countryName = (code: string) => (/^[A-Z]{2}$/.test(code) ? REGIONS.of(code) : code);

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

// Hindi words that people write in English letters. The same list as in backend/internal/language.
const HINGLISH = new Set(
  `hai hain hoon hun tha thi hoga hogi kya kyu kyun kyon kaise kaisa kaisi kaha kahan kab kaun kitna kitne
nahi nahin nhi haan acha accha achha theek thik bahut bhut bohot abhi mera meri mere tera teri tere tum tumhe tumhara aap aapka aapki aapko
hum hame humein humko woh yeh kar kro karo karna karke raha rahi rahe rha rhi gaya gayi gya diya liya dekh dekho bol bolo bolna suno chal chalo
pata matlab lekin aur bhi yaar bhai didi dost ji ka ki ke ko se mein mujhe mujhko tujhe kuch kuchh sab sabhi namaste shukriya dhanyavaad
ghar kaam paisa aaj kal subah shaam raat din log baat jaldi phir fir wala wali wale hua hui hue`.split(
    /\s+/,
  ),
);
function writtenHindi(text: string) {
  const words = text.toLowerCase().match(/\p{L}+/gu) ?? [];
  const hindi = words.filter((w) => HINGLISH.has(w)).length;
  return (
    (hindi >= 2 && hindi * 10 >= words.length * 3) ||
    (words.length === 1 && hindi === 1 && text.length > 3)
  );
}

/** Instructions inside a text, such as a pause. Each one costs a single credit. */
const TAGS = /<\/?(?:break|speed|volume|emotion|spell)\b[^<>]*>/g;
/** The words of a script, without instructions. */
export const spokenWords = (text: string) =>
  text.replace(TAGS, "").replaceAll("[laughter]", "").replace(/ {2,}/g, " ");

/** The language some text is probably in, preferring the voice's own when the letters allow it. */
export function guess(written: string, own: string): string {
  const text = written.replace(TAGS, " ");
  for (const [letters, languages] of SCRIPTS)
    if (letters.test(text)) return languages.includes(own) ? own : (languages[0] as string);
  if (/\p{Script=Latin}/u.test(text) && (own === "hi" || own === "en") && writtenHindi(text))
    return "hi";
  if (/\p{Script=Latin}/u.test(text)) return LATIN.includes(own) ? own : "en";
  return own;
}

/** People see letters, not bytes, so one letter costs one credit in every alphabet. */
export const count = (text: string) => [...text.trim().replace(TAGS, "·")].length;
export const number = (n: number) => n.toLocaleString("en-IN");
export const clock = (seconds: number) =>
  `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, "0")}`;
