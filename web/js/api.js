// All data lives on the server. Every function here keeps the name and the result
// it had when it ran in the browser, so the pages did not have to change much.
// The rules (time conflicts, prerequisites, roles) are checked in internal/api.

class ApiError extends Error {
  constructor(message, extra) {
    super(message);
    this.name = "ApiError";
    Object.assign(this, extra);
  }
}

const WEEK_DAYS = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
const COMPLAINT_STATUSES = ["Open", "In progress", "Resolved"];
const NEWS_CATEGORIES = ["General", "Registration", "Exams", "Cancellation", "Holiday"];
const NEWS_AUDIENCES = ["All", "Students", "Instructors"];

// The page keeps the answers of the last half minute. Going back to a page, or
// switching a tab or a filter, then draws at once instead of asking the server
// again. Any change (POST, PUT, DELETE) forgets them all, so a page never shows
// data older than the person's own last action. Answers that must be live (the
// bell, the check-in) are never kept. The server adds an ETag to every answer,
// so even a new question about unchanged data comes back as a body-less 304.
const ANSWER_MEMORY_MS = 30000;
const LIVE_ANSWERS = /^\/api\/(notifications|checkins|me$|demo-accounts)|\/checkin(\?|$)/;
const rememberedAnswers = new Map();

function forgetAnswers() {
  rememberedAnswers.clear();
}

// request sends one call to the server. When the server refuses, it throws an
// ApiError that carries the server's message and any extra fields (alternatives).
// The X-Language header makes the server answer in the chosen language.
async function request(method, path, body) {
  if (method !== "GET" || LIVE_ANSWERS.test(path)) {
    const result = await send(method, path, body);
    if (method !== "GET") forgetAnswers();
    return result;
  }
  const key = `${I18N.current} ${path}`;
  const kept = rememberedAnswers.get(key);
  if (kept && Date.now() - kept.time < ANSWER_MEMORY_MS) return structuredClone(await kept.answer);
  const answer = send(method, path, body);
  rememberedAnswers.set(key, { time: Date.now(), answer });
  try {
    return structuredClone(await answer);
  } catch (error) {
    rememberedAnswers.delete(key);
    throw error;
  }
}

async function send(method, path, body) {
  const options = { method, credentials: "same-origin", headers: { "X-Language": I18N.current } };
  if (body !== undefined) {
    options.headers["Content-Type"] = "application/json";
    options.body = JSON.stringify(body);
  }

  let response;
  try {
    response = await fetch(path, options);
  } catch (error) {
    throw new ApiError(t("The server cannot be reached. Check your connection and try again."));
  }

  const result = await response.json().catch(() => null);
  if (!response.ok) throw refusal(response, result);
  return result;
}

// refusal turns a refused answer into an ApiError. 401 means the session is over
// (a login on another device, a new password): the login page opens and says why.
function refusal(response, result) {
  const error = new ApiError((result && result.message) || t("Something went wrong on the server."), {
    ...result,
    status: response.status
  });
  if (response.status === 401 && Auth.user) Auth.sessionEnded(error.message);
  return error;
}

// downloadFile saves a file from the server: a CSV export or a sample. It goes
// through fetch, so the X-Language header makes the column names come in the
// chosen language; the file then reaches the browser through a Blob and a
// temporary <a download>. A refusal throws an ApiError, as request() does.
async function downloadFile(path, filename) {
  let response;
  try {
    response = await fetch(path, { credentials: "same-origin", headers: { "X-Language": I18N.current } });
  } catch (error) {
    throw new ApiError(t("The server cannot be reached. Check your connection and try again."));
  }
  if (!response.ok) throw refusal(response, await response.json().catch(() => null));
  const blob = await response.blob();
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = filename || fileNameOf(response) || "export.csv";
  link.hidden = true;
  document.body.appendChild(link);
  link.click();
  link.remove();
  // The browser has started saving; the address of the Blob is freed a little later.
  setTimeout(() => URL.revokeObjectURL(link.href), 10000);
}

// fileNameOf reads the name the server gave the file: attachment; filename=courses.csv.
function fileNameOf(response) {
  const match = /filename="?([^";]+)"?/i.exec(response.headers.get("Content-Disposition") || "");
  return match ? match[1] : "";
}

const part = encodeURIComponent;

const Api = {
  resetDemoData: () => request("POST", "/api/reset"),

  getCourses: () => request("GET", "/api/courses"),

  getEnrollmentPreview: (studentId, courseCode) =>
    request("GET", `/api/courses/${part(courseCode)}/preview?student=${part(studentId)}`),

  enroll: (studentId, courseCode) =>
    request("POST", "/api/enrollments", { student_id: studentId, course_code: courseCode }),

  getStudentEnrollments: (studentId) => request("GET", `/api/students/${part(studentId)}/enrollments`),

  getStudentRecords: (studentId) => request("GET", `/api/students/${part(studentId)}/records`),

  getTranscript: (studentId) => request("GET", `/api/students/${part(studentId)}/transcript`),

  sendComplaint: (studentId, subject, message, courseCode) =>
    request("POST", "/api/complaints", { student_id: studentId, subject, message, course_code: courseCode }),

  getStudentComplaints: (studentId) => request("GET", `/api/students/${part(studentId)}/complaints`),

  getCourseRoster: (courseCode) => request("GET", `/api/courses/${part(courseCode)}/roster`),

  getInstructorCourses: (instructorId) => request("GET", `/api/instructors/${part(instructorId)}/courses`),

  getInstructorSchedule: (instructorId) => request("GET", `/api/instructors/${part(instructorId)}/schedule`),

  getClassDates: (courseCode) => request("GET", `/api/courses/${part(courseCode)}/class-dates`),

  getAttendanceSheet: (courseCode, classDate) =>
    request("GET", `/api/courses/${part(courseCode)}/attendance?date=${part(classDate)}`),

  setAttendance: (enrollmentId, classDate, present) =>
    request("PUT", `/api/enrollments/${enrollmentId}/attendance`, { class_date: classDate, present }),

  // parts: { attestation1, attestation2, final_exam }; an empty part is not in yet.
  setGrade: (enrollmentId, parts) => request("PUT", `/api/enrollments/${enrollmentId}/grade`, parts),

  publishGrades: (courseCode) => request("POST", `/api/courses/${part(courseCode)}/publish-grades`),

  searchEnrollments: (studentId, courseCode) =>
    request("GET", `/api/enrollments?student=${part(studentId)}&course=${part(courseCode)}`),

  cancelEnrollment: (enrollmentId, reason) =>
    request("POST", `/api/enrollments/${enrollmentId}/cancel`, { reason }),

  getInstructors: () => request("GET", "/api/instructors"),

  changeCourseTime: (courseCode, dayOfWeek, startTime, endTime, confirmConflicts) =>
    request("PUT", `/api/courses/${part(courseCode)}/time`, {
      day_of_week: dayOfWeek,
      start_time: startTime,
      end_time: endTime,
      confirm_conflicts: Boolean(confirmConflicts)
    }),

  assignInstructor: (courseCode, instructorId) =>
    request("PUT", `/api/courses/${part(courseCode)}/instructor`, { instructor_id: instructorId }),

  changeCourseSeats: (courseCode, seats) => request("PUT", `/api/courses/${part(courseCode)}/seats`, { seats }),

  getAllComplaints: (status) => request("GET", `/api/complaints?status=${part(status || "")}`),

  answerComplaint: (complaintId, reply, status) =>
    request("PUT", `/api/complaints/${complaintId}`, { reply, status }),

  getFreeSeatsReport: () => request("GET", "/api/reports/free-seats"),

  getAttendanceReport: () => request("GET", "/api/reports/attendance"),

  getRegistrarLog: () => request("GET", "/api/registrar-log"),

  // scope "mine" keeps news for everybody and for the person's own courses.
  getNews: (category, scope) =>
    request("GET", `/api/news?category=${part(category || "")}&scope=${part(scope || "")}`),

  addNews: (form) => request("POST", "/api/news", form),

  updateNews: (newsId, form) => request("PUT", `/api/news/${newsId}`, form),

  deleteNews: (newsId) => request("DELETE", `/api/news/${newsId}`),

  search: (query) => request("GET", `/api/search?q=${part(query)}`),

  getFreeRooms: (day, start, end) =>
    request("GET", `/api/rooms/free?day=${part(day)}&start=${part(start)}&end=${part(end)}`),

  getRoomDay: (day) => request("GET", `/api/rooms/day?day=${part(day)}`),

  importFromWsp: (text, dryRun) => request("POST", "/api/wsp/import", { text, dry_run: dryRun }),

  importWspNews: (text, dryRun) => request("POST", "/api/wsp/news", { text, dry_run: dryRun }),

  getWspImports: () => request("GET", "/api/wsp/imports"),

  // The med center. Times go both ways as Almaty time, "YYYY-MM-DDTHH:MM".
  med: {
    specialists: () => request("GET", "/api/med/specialists"),
    slots: (specialistId, date) =>
      request("GET", `/api/med/slots?specialist=${part(specialistId)}&date=${part(date || "")}`),
    appointments: (date, specialistId) =>
      request("GET", `/api/med/appointments?date=${part(date || "")}&specialist=${part(specialistId || "")}`),
    book: (specialistId, startsAt, reason) =>
      request("POST", "/api/med/appointments", { specialist_id: specialistId, starts_at: startsAt, reason }),
    cancel: (appointmentId) => request("POST", `/api/med/appointments/${appointmentId}/cancel`),
    markDone: (appointmentId) => request("POST", `/api/med/appointments/${appointmentId}/done`)
  },

  // Own notifications, newest first: { items, unread }.
  getNotifications: () => request("GET", "/api/notifications"),

  // Marks one notification as read, or all of them without an id. Answers { unread }.
  markNotificationsRead: (id) => request("POST", "/api/notifications/read", id ? { id } : {}),

  // The check-in by the student. The instructor opens, watches and closes it...
  openCheckin: (courseCode, minutes) => request("POST", `/api/courses/${part(courseCode)}/checkin`, { minutes }),

  getCheckin: (courseCode) => request("GET", `/api/courses/${part(courseCode)}/checkin`),

  closeCheckin: (courseCode, markAbsent) =>
    request("POST", `/api/courses/${part(courseCode)}/checkin/close`, { mark_absent: Boolean(markAbsent) }),

  // ...and the student sees the open ones and checks in with the code.
  getOpenCheckins: () => request("GET", "/api/checkins/open"),

  checkIn: (courseCode, code) => request("POST", "/api/checkins", { course_code: courseCode, code }),

  // Files for Excel. download() saves any file of the server; without a filename
  // the name comes from the server, with the date in it.
  download: (path, filename) => downloadFile(path, filename),
  exportCourses: () => downloadFile("/api/export/courses"),
  exportEnrollments: (studentId, courseCode) =>
    downloadFile(`/api/export/enrollments?student=${part(studentId)}&course=${part(courseCode)}`),
  exportFreeSeats: () => downloadFile("/api/export/free-seats"),
  exportAttendanceRisk: () => downloadFile("/api/export/attendance-risk"),
  exportRoster: (courseCode) => downloadFile(`/api/export/courses/${part(courseCode)}/roster`),
  exportTranscript: (studentId) => downloadFile(`/api/export/students/${part(studentId)}/transcript`),

  // The admin panel of the registrar's office.
  admin: {
    students: () => request("GET", "/api/admin/students"),
    addStudent: (form) => request("POST", "/api/admin/students", form),
    editStudent: (studentId, form) => request("PUT", `/api/admin/students/${part(studentId)}`, form),
    deleteStudent: (studentId) => request("DELETE", `/api/admin/students/${part(studentId)}`),
    instructors: () => request("GET", "/api/admin/instructors"),
    addInstructor: (form) => request("POST", "/api/admin/instructors", form),
    editInstructor: (instructorId, form) => request("PUT", `/api/admin/instructors/${instructorId}`, form),
    deleteInstructor: (instructorId) => request("DELETE", `/api/admin/instructors/${instructorId}`),
    addCourse: (form) => request("POST", "/api/admin/courses", form),
    editCourse: (courseCode, form) => request("PUT", `/api/admin/courses/${part(courseCode)}`, form),
    deleteCourse: (courseCode) => request("DELETE", `/api/admin/courses/${part(courseCode)}`),
    accounts: () => request("GET", "/api/admin/accounts"),
    setPassword: (login, password) => request("PUT", `/api/admin/accounts/${part(login)}/password`, { password }),
    deleteAccount: (login) => request("DELETE", `/api/admin/accounts/${part(login)}`),
    // names in the three languages: { source, en, ru, kk }; an empty text removes it
    translations: () => request("GET", "/api/admin/translations"),
    saveTranslation: (item) => request("PUT", "/api/admin/translations", item),
    // kind is "students" or "instructors"; with dryRun nothing is saved.
    importPeople: (kind, text, dryRun) => request("POST", `/api/admin/import/${part(kind)}`, { csv: text, dry_run: dryRun }),
    importSample: (kind) => downloadFile(`/api/admin/import/sample/${part(kind)}`)
  }
};
