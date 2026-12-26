import "server-only";

/**
 * Who runs Vocabbia, as the law and Razorpay want it shown. The details are typed into Render and not
 * kept in this public repository. Whatever is missing is left out.
 */
export const business = () => ({
  name: process.env.BUSINESS_NAME,
  address: process.env.BUSINESS_ADDRESS,
  email: process.env.SUPPORT_EMAIL,
  phone: process.env.SUPPORT_PHONE,
  telegram: process.env.SUPPORT_TELEGRAM?.replace(/^@/, ""),
  officer: process.env.GRIEVANCE_OFFICER ?? process.env.BUSINESS_NAME,
});
/** The rules changed last on this day. */
export const CHANGED = "26 December 2026";
