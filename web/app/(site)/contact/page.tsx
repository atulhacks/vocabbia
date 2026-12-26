import Link from "next/link";
import { business } from "@/lib/business";
import { Letter } from "@/ui/site/letter";

export const metadata = {
  title: "Contact",
  description: "How to reach the people behind Vocabbia.",
};

export default async function Page({ searchParams }: PageProps<"/contact">) {
  const { about } = await searchParams;
  const us = business();
  return (
    <>
      <h1>Contact us</h1>
      <p className="intro">
        We answer within 48 hours. To report a copied voice, use the{" "}
        <Link href="/report">report form</Link>, which we read first.
      </p>
      <dl className="facts">
        {us.name && (
          <>
            <dt>Business</dt>
            <dd>{us.name}</dd>
          </>
        )}
        {us.address && (
          <>
            <dt>Address</dt>
            <dd>{us.address}</dd>
          </>
        )}
        {us.email && (
          <>
            <dt>Email</dt>
            <dd>
              <a href={`mailto:${us.email}`} className="underline">
                {us.email}
              </a>
            </dd>
          </>
        )}
        {us.phone && (
          <>
            <dt>Phone</dt>
            <dd>
              <a href={`tel:${us.phone.replaceAll(/[^+\d]/g, "")}`} className="underline">
                {us.phone}
              </a>
            </dd>
          </>
        )}
        {us.telegram && (
          <>
            <dt>Telegram</dt>
            <dd>
              <a href={`https://t.me/${us.telegram}`} className="underline">
                @{us.telegram}
              </a>
            </dd>
          </>
        )}
        {us.officer && (
          <>
            <dt>Grievance officer</dt>
            <dd>{us.officer}</dd>
          </>
        )}
      </dl>
      <h2>Send a message</h2>
      <Letter about={["help", "payment", "privacy"].find((t) => t === about)} />
    </>
  );
}
