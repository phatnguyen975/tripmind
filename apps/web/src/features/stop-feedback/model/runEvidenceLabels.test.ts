import { expect, it } from "vitest";
import {
  describeArgumentValidity,
  describeAttemptOutcome,
  describeCallOrigin,
  describeRunStatus,
} from "./runEvidenceLabels";

const statuses = [
  "queued",
  "processing",
  "awaiting_confirmation",
  "completed",
  "limited",
  "failed",
  "cancelled",
];
const outcomes = [
  "reserved",
  "succeeded",
  "rejected",
  "interrupted",
  "failed",
] as const;

it.each([
  [
    "vi" as const,
    {
      statuses: [
        "Đang chờ xử lý",
        "Đang xử lý",
        "Chờ xác nhận",
        "Đã hoàn tất",
        "Đã chạm giới hạn",
        "Không hoàn tất",
        "Đã huỷ",
      ],
      origins: ["Mô hình", "Hệ thống", "Không ghi nhận"],
      validity: ["Hợp lệ", "Không hợp lệ", "Không ghi nhận"],
      outcomes: [
        "Đã giữ chỗ",
        "Thành công",
        "Bị từ chối",
        "Bị gián đoạn",
        "Thất bại",
      ],
    },
  ],
  [
    "en" as const,
    {
      statuses: [
        "Queued",
        "Processing",
        "Awaiting confirmation",
        "Completed",
        "Limit reached",
        "Failed",
        "Cancelled",
      ],
      origins: ["Model", "Backend", "Not recorded"],
      validity: ["Valid", "Invalid", "Not recorded"],
      outcomes: ["Reserved", "Succeeded", "Rejected", "Interrupted", "Failed"],
    },
  ],
])("labels every recorded value in %s", (locale, expected) => {
  expect({
    statuses: statuses.map((status) => describeRunStatus(locale, status)),
    origins: (["model", "backend", null] as const).map((origin) =>
      describeCallOrigin(locale, origin),
    ),
    validity: [true, false, null].map((valid) =>
      describeArgumentValidity(locale, valid),
    ),
    outcomes: outcomes.map((outcome) =>
      describeAttemptOutcome(locale, outcome),
    ),
  }).toEqual(expected);
});

it.each(["paused", "toString"])(
  "shows the unknown status %s as recorded",
  (status) => {
    expect(describeRunStatus("vi", status)).toBe(status);
  },
);
