export const tripDays = ["2027-01-01", "2027-01-02"];

export const travelers = [
  { id: "linh", name: "Linh" },
  { id: "minh", name: "Minh" },
  { id: "an", name: "An" },
];

export const places = {
  museum: {
    vi: "Bảo tàng Mỹ thuật TP.HCM",
    en: "Ho Chi Minh City Museum of Fine Arts",
    area: "Quận 1",
    areaEn: "District 1",
    indoor: true,
    base: 30000,
    options: [
      {
        id: "museum-guide",
        vi: "Thuyết minh",
        en: "Audio guide",
        price: 50000,
      },
    ],
  },
  cafe: {
    vi: "Cà phê vợt Phan Đình Phùng",
    en: "Phan Dinh Phung Filter Coffee",
    area: "Phú Nhuận",
    areaEn: "Phu Nhuan",
    indoor: true,
    base: 0,
    options: [
      { id: "coffee", vi: "Cà phê sữa", en: "Milk coffee", price: 35000 },
    ],
  },
  park: {
    vi: "Công viên Bến Bạch Đằng",
    en: "Bach Dang Wharf Park",
    area: "Quận 1",
    areaEn: "District 1",
    indoor: false,
    base: 0,
    options: [],
  },
  palace: {
    vi: "Dinh Độc Lập",
    en: "Independence Palace",
    area: "Quận 1",
    areaEn: "District 1",
    indoor: true,
    base: 40000,
    options: [
      {
        id: "palace-tour",
        vi: "Vé tham quan mở rộng",
        en: "Extended admission",
        price: 65000,
        covers: true,
      },
    ],
  },
  gardens: {
    vi: "Thảo Cầm Viên Sài Gòn",
    en: "Saigon Zoo and Botanical Gardens",
    area: "Quận 1",
    areaEn: "District 1",
    indoor: false,
    base: 60000,
    options: [],
  },
  market: {
    vi: "Chợ Bến Thành",
    en: "Ben Thanh Market",
    area: "Quận 1",
    areaEn: "District 1",
    indoor: true,
    base: 0,
    options: [],
  },
};

export function newStop(id, date, place, start, duration) {
  return { id, date, place, start, duration, selections: {} };
}

export function initialStops() {
  const cafe = newStop("coffee-stop", tripDays[0], "cafe", 660, 45);
  cafe.selections = Object.fromEntries(
    travelers.map(({ id }) => [id, { coffee: 1 }]),
  );
  return [
    newStop("museum-stop", tripDays[0], "museum", 540, 75),
    cafe,
    newStop("park-stop", tripDays[0], "park", 840, 60),
    newStop("palace-stop", tripDays[1], "palace", 540, 90),
  ];
}

export const scenarios = [
  ["normal", "Lịch nhóm có thể sửa", "Editable group itinerary"],
  ["checks", "Vi phạm lịch và cảnh báo", "Validation and warnings"],
  ["conflict", "Xung đột khi cập nhật", "Conflict on update"],
  ["estimate", "Chi phí thay đổi", "Spending changes"],
  [
    "unavailable",
    "Dữ liệu tạm thời gián đoạn",
    "Evidence temporarily unavailable",
  ],
  ["lost", "Mất phản hồi khi cập nhật", "Lost update response"],
  ["revoked", "Mất quyền khi cập nhật", "Access revoked on update"],
  ["agent", "Lịch tạo bằng Agent", "Agent-created itinerary"],
  ["past", "Ngày khởi hành đã qua", "Past departure date"],
  ["individual", "Lịch cá nhân", "Individual itinerary"],
  ["legacy", "Máy chủ chưa hỗ trợ sửa", "Editing unsupported by server"],
  ["missing", "Không tìm thấy lịch", "Schedule not found"],
  ["signed-out", "Chưa đăng nhập", "Signed out"],
  ["loading", "Đang tải lịch đã lưu", "Loading the saved itinerary"],
  ["load-error", "Lỗi tải lịch", "Schedule load failed"],
  ["save-error", "Lỗi cập nhật có thể thử lại", "Retryable update failure"],
  [
    "update-invalid",
    "Vi phạm phát sinh khi cập nhật",
    "Validation failure on update",
  ],
  [
    "update-unavailable",
    "Dữ liệu gián đoạn khi cập nhật",
    "Evidence unavailable on update",
  ],
];
