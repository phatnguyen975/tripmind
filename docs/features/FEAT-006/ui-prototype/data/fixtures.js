import { places } from "../../../FEAT-002/ui-prototype/data/hcm-r1.js";

export const guests = [
  "Linh",
  "Minh",
  "An",
  "Hà",
  "Bảo",
  "Vân",
  "Quân",
  "Chi",
  "Huy",
  "Tú",
  "Ngân",
  "Trang",
  "Phúc",
  "Lan",
  "Duy",
  "Hương",
  "Nam",
  "Yến",
  "Thảo",
  "Vy",
];
export const candidates = [
  [
    "p001",
    [9, 8, 7],
    [
      "Hiện vật lịch sử hợp với sở thích của Linh.",
      "Khu trưng bày ngoài trời có nhiều góc chụp.",
      "Các khu trưng bày cách nhau một quãng đi bộ ngắn.",
    ],
    [
      "The exhibits match Linh’s interest in history.",
      "The outdoor displays offer several photo stops.",
      "The exhibition areas are a short walk apart.",
    ],
  ],
  [
    "p018",
    [8, 9, 8],
    [
      "Các hiệu sách là một điểm dừng yên tĩnh.",
      "Dãy hiệu sách hợp với sở thích chụp ảnh phố.",
      "Tuyến phố đi bộ thuận tiện để dạo bộ.",
    ],
    [
      "The bookshops make a quiet stop.",
      "The bookshop frontage suits street photography.",
      "The pedestrian street is easy to explore on foot.",
    ],
  ],
  [
    "p003",
    [9, 9, 7],
    [
      "Bộ sưu tập mỹ thuật có cả tranh và điêu khắc.",
      "Kiến trúc dinh thự phù hợp để ngắm và chụp.",
      "Không gian trong nhà thuận tiện khi trời mưa.",
    ],
    [
      "The collection includes painting and sculpture.",
      "The mansion architecture offers photo subjects.",
      "The indoor galleries suit a rainy spell.",
    ],
  ],
  [
    "p143",
    [7, 8, 9],
    [
      "Quán gần chợ, thuận tiện nghỉ giữa các điểm.",
      "Địa chỉ gần chợ thuận tiện kết hợp dạo phố.",
      "Quán có trà ô long hợp với sở thích của An.",
    ],
    [
      "The shop is near the market for a break between stops.",
      "The market location makes it easy to combine with a walk.",
      "The oolong menu matches An’s interest in tea.",
    ],
  ],
  [
    "p004",
    [9, 8, 6],
    [
      "Dinh Gia Long có trưng bày về lịch sử thành phố.",
      "Dinh thự có kiến trúc cổ điển dễ nhận biết.",
      "Đây là một lựa chọn tham quan trong nhà.",
    ],
    [
      "Gia Long Palace exhibits the city’s history.",
      "The palace has distinctive classical architecture.",
      "This is an indoor place to visit.",
    ],
  ],
  [
    "p017",
    [7, 9, 9],
    [
      "Tuyến đi bộ đi qua khu trung tâm.",
      "Không gian rộng phù hợp để chụp ảnh phố.",
      "Đây là điểm đi bộ ngoài trời ở trung tâm.",
    ],
    [
      "The pedestrian street runs through the centre.",
      "The open space works well for street photography.",
      "It offers a central outdoor walk.",
    ],
  ],
  [
    "p033",
    [8, 7, 7],
    [
      "Ngôi chùa là một điểm tham quan văn hóa.",
      "Kiến trúc chùa thêm một chủ đề cho chuyến đi.",
      "Điểm dừng này nằm ở Quận 3.",
    ],
    [
      "The pagoda is a cultural stop.",
      "The architecture adds another subject to the visit.",
      "This stop is in District 3.",
    ],
  ],
  [
    "p080",
    [7, 8, 9],
    [
      "Chợ đêm thêm một điểm khám phá về tối.",
      "Các quầy hàng là chủ đề ảnh đường phố.",
      "Khu chợ có các lựa chọn ăn uống buổi tối.",
    ],
    [
      "The night market adds an evening place to explore.",
      "The stalls offer street photography subjects.",
      "The market offers evening food options.",
    ],
  ],
].map(([id, scores, vi, en]) => ({
  ...places.find((place) => place.id === id),
  scores,
  vi,
  en,
}));

export { places };
export const findPlace = (id) => places.find((place) => place.id === id);
export const prices = {
  p001: 60000,
  p018: 0,
  p003: 60000,
  p143: 54000,
  p004: 60000,
  p017: 0,
  p033: 0,
  p080: 40000,
};
export const draftFor = (ids) =>
  ids.map((placeId, index) => ({
    id: String(index + 1),
    placeId,
    time: [
      "09:00",
      "10:30",
      "13:00",
      "14:30",
      "16:00",
      "17:30",
      "19:00",
      "20:30",
    ][index],
    duration: 45,
    quantities: guests.map(() => 1),
  }));

export function fixture(scene) {
  const state = {
    scene,
    mode: "agent",
    group: true,
    people: [0, 1, 2],
    start: "2026-12-12",
    end: "2026-12-12",
    opens: "08:00",
    closes: "21:00",
    budget: 900000,
    origin: "p017",
    access: "creator",
    closed: false,
    saved: false,
    draft: [],
    draftRevision: 1,
    inputRevision: 1,
    estimateChanged: false,
    addOn: 0,
    run: null,
    faultUsed: false,
  };
  if (scene === "start") return state;
  state.run = {
    id: 1,
    inputRevision: 1,
    draftRevision: 1,
    step: "proposal",
    language: "vi",
    pinned: [],
    removed: [],
    selectionRevision: 1,
    confirmed: false,
    editable: true,
    result: [],
  };
  if (scene === "largeGroup") {
    state.people = guests.map((_, id) => id);
    state.budget = 4500000;
  } else if (scene === "partial" || scene === "emptyProposal") {
    state.run.step = "partial";
  } else if (scene === "reconnect") {
    state.run.step = "building";
    state.run.offline = true;
    state.run.confirmed = true;
  } else if (scene === "limited" || scene === "unchecked") {
    state.run.step = scene;
    state.run.result = draftFor(["p001", "p143", "p017"]);
    state.run.result[0].time = "07:00";
    state.run.confirmed = true;
    state.draft = draftFor(["p018"]);
  } else if (scene === "failed") {
    state.run.step = "failed";
    state.draft = draftFor(["p018"]);
  } else if (
    scene === "editor" ||
    scene === "price" ||
    scene === "saved" ||
    scene === "cap"
  ) {
    state.run.step = "completed";
    state.run.confirmed = true;
    state.run.result = draftFor(["p001", "p143", "p017"]);
    state.draft = structuredClone(state.run.result);
    state.draftRevision = 2;
    state.saved = scene === "saved";
    if (scene === "cap") state.draft[1].quantities[1] = 2;
  } else if (["signin", "denied", "missing"].includes(scene)) {
    state.access = scene;
  } else if (scene === "cancelled") {
    state.closed = true;
    state.run.step = "cancelled";
    state.draft = draftFor(["p018"]);
  }
  return state;
}
