import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { stopFeedbackMessages } from "../locales/messages";

export function MyStopReportsLink() {
  const { locale } = useLocale();
  return (
    <Link
      to="/stop-reports"
      className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
    >
      {stopFeedbackMessages[locale].myReportsTitle}
    </Link>
  );
}
