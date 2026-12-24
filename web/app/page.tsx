import { BiaFlat } from "@/ui/bia-flat";

export default function ComingSoon() {
  return (
    <main className="grid min-h-svh grid-rows-[auto_1fr] bg-hero px-[max(5vw,16px)]">
      <p className="py-6 font-logo text-3xl">Vocabbia</p>
      <div className="mx-auto grid w-full max-w-[1240px] items-center gap-8 pb-16 md:grid-cols-[1.1fr_1fr]">
        <div>
          <h1 className="text-balance font-extrabold text-[clamp(42px,5.8vw,80px)] leading-none tracking-tight [font-stretch:112%]">
            Type anything. Hear it in your voice.
          </h1>
          <p className="mt-6 max-w-[34ch] text-xl leading-relaxed">
            Bia is still learning to talk. The studio opens here soon.
          </p>
        </div>
        <BiaFlat className="mx-auto w-full max-w-[460px] max-md:row-start-1 max-md:max-w-[260px]" />
      </div>
    </main>
  );
}
