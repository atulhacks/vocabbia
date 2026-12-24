"use client";
import { useEffect, useState } from "react";
import { BiaStage } from "./bia";

export function HeroStage() {
  const [dark, setDark] = useState(false);
  useEffect(() => {
    const night = matchMedia("(prefers-color-scheme: dark)");
    const see = () => setDark(night.matches);
    see();
    night.addEventListener("change", see);
    return () => night.removeEventListener("change", see);
  }, []);
  return <BiaStage shift={0.215} ground={dark ? "#7A1B52" : "#FFB8D4"} />;
}
