import Link from "next/link";
import { CHANGED } from "@/lib/business";

export const metadata = {
  title: "Refunds and cancelling",
  description: "How to stop a Vocabbia plan, and when you get your money back.",
};

export default function Page() {
  return (
    <>
      <h1>Refunds and cancelling</h1>
      <p className="intro">Last changed on {CHANGED}.</p>
      <h2>Cancelling</h2>
      <p>
        You can stop your plan at any time, and it costs nothing. On the website, open <b>Plan</b>{" "}
        and choose Cancel plan. In Telegram, open <b>My plan</b> and tap Stop renewing.
      </p>
      <p>Your plan stays open until the end of the month you paid for. Then it ends by itself.</p>
      <h2>When you get your money back</h2>
      <ul>
        <li>
          <b>You changed your mind.</b> Ask within 7 days of paying, and you get everything back if
          you have used less than a tenth of that month’s credits.
        </li>
        <li>
          <b>You were charged twice,</b> or after you cancelled. You always get that money back.
        </li>
        <li>
          <b>It didn’t work.</b> If Vocabbia was broken for you and we couldn’t fix it within 7 days
          of your message, you get that month back.
        </li>
      </ul>
      <p>
        After 7 days, or once more of the credits are used, we don’t refund the month. Speech that
        fails is never charged, so there is nothing to refund for it. If we close an account because
        its owner broke the <Link href="/terms">rules</Link>, we don’t refund it.
      </p>
      <h2>How to ask</h2>
      <p>
        <Link href="/contact?about=payment">Write to us</Link> with the email address or Telegram
        name of your account and the day you paid. We answer within 48 hours.
      </p>
      <h2>How long it takes</h2>
      <p>
        We send the money back the way it came. Razorpay refunds usually arrive in 5 to 7 working
        days, depending on your bank. Telegram Stars usually come back within minutes.
      </p>
      <p>When a whole payment is refunded, the plan it paid for closes at once.</p>
      <h2>Delivery</h2>
      <p>
        Vocabbia is a digital service. Nothing is shipped. Your plan opens as soon as the payment is
        confirmed, usually within a minute.
      </p>
    </>
  );
}
