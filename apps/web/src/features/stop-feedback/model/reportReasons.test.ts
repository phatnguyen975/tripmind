import { expect, it } from "vitest";
import { listReportReasons } from "./reportReasons";

it.each([
  [
    "vi" as const,
    [
      [
        "closed",
        "Đã đóng cửa",
        "Địa điểm ngừng hoạt động hoặc đóng cửa vào khung giờ đã lên lịch.",
      ],
      [
        "wrong_price",
        "Sai giá",
        "Giá thực tế tại điểm dừng khác với mức giá đã kiểm chứng.",
      ],
      [
        "too_far",
        "Quá xa",
        "Khoảng cách hoặc thời gian di chuyển thực tế bất hợp lý.",
      ],
      [
        "poor_fit",
        "Không phù hợp",
        "Trải nghiệm thực tế không phù hợp với sở thích hoặc ngữ cảnh chuyến đi.",
      ],
    ],
  ],
  [
    "en" as const,
    [
      [
        "closed",
        "Closed",
        "The place was closed or unavailable during the scheduled time.",
      ],
      [
        "wrong_price",
        "Wrong price",
        "Actual prices differed from the checked price shown in the schedule.",
      ],
      [
        "too_far",
        "Too far away",
        "Actual travel distance or motorbike time was impractical.",
      ],
      [
        "poor_fit",
        "Poor fit",
        "The stop did not fit the trip preferences or context.",
      ],
    ],
  ],
])("lists the four reasons in order in %s", (locale, expected) => {
  expect(listReportReasons(locale)).toEqual(
    expected.map(([reason, label, description]) => ({
      reason,
      label,
      description,
    })),
  );
});
