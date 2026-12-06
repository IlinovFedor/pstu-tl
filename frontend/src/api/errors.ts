// Тексты ошибок для пользователя. Единственное место, где ErrorCode превращается в русский текст.
import type { ErrorCode } from './types';

export const errorMessages: Record<ErrorCode, string> = {
  badRequest: 'Сервер не принял данные. Проверьте поля и повторите.',
  unauthorized: 'Неверный логин или пароль.',
  forbidden: 'Недостаточно прав для этой операции.',
  unknownYear: 'Учебный год не найден.',
  teacherNotFound: 'Человека нет в составе года или он там диспетчер: часы назначаются только преподавателям состава года.',
  unknownYearTeacher: 'Человека нет в составе этого года.',
  unknownGroup: 'Группа не найдена.',
  unknownDiscipline: 'Дисциплина не найдена.',
  unknownFaculty: 'Факультет не найден.',
  unknownSpecialization: 'Специальность не найдена.',
  unknownDepartment: 'Кафедра не найдена.',
  unknownBuilding: 'Корпус не найден.',
  unknownClassroom: 'Аудитория не найдена.',
  unknownUser: 'Пользователь не найден.',
  fileNotFound: 'Файл не найден.',
  unknownRecord: 'Запись не найдена.',
  unknownLogSet: 'Операция не найдена.',
  cannotRevert: 'Эту операцию нельзя откатить при текущем состоянии данных. Ничего не изменилось.',
  duplicateFileName: 'Файл с таким именем уже загружен в этот год.',
  duplicateFileData: 'Шахматка с тем же планом уже загружена в этот год.',
  invalidFileData: 'Файл не читается как шахматка, в нём нет строк или есть ошибки.',
  liveFileExists: 'В году уже есть шахматка. Удалите её, чтобы загрузить новую: строки сведутся с записями, распределение сохранится.',
  duplicateLogin: 'Такой логин уже занят, в том числе удалённым пользователем.',
  duplicateName: 'Такое имя уже занято, в том числе удалённой записью или удалённым пользователем.',
  teacherHasHours: 'У человека есть часы в записях этого года, поэтому он не может стать диспетчером. Сначала снимите назначения.',
  jobRequired: 'Человека нет в составах других лет: выберите должность.',
  alreadyInYear: 'Человек уже есть в составе года. Если его удалили из состава, восстановите его: «Показать удалённые» и «Восстановить в составе».',
  notImplemented: 'Эта функция ещё не реализована на сервере.',
  internal: 'Внутренняя ошибка сервера. Повторите позже.',
};

const statusFallback: Record<number, string> = {
  0: 'Нет связи с сервером.',
  400: errorMessages.badRequest,
  401: errorMessages.unauthorized,
  403: errorMessages.forbidden,
  404: 'Не найдено.',
  409: 'Конфликт состояния данных.',
  500: errorMessages.internal,
  501: errorMessages.notImplemented,
};

/** Ошибка API: HTTP-статус, код из схемы, `message` сервера и сырое тело (например, ImportError.cells) */
export class ApiError extends Error {
  readonly status: number;
  readonly code: ErrorCode | null;
  readonly detail: string | null;
  readonly body: unknown;

  constructor(status: number, code: ErrorCode | null, detail: string | null, body: unknown) {
    super(code ?? `HTTP ${status}`);
    this.status = status;
    this.code = code;
    this.detail = detail;
    this.body = body;
  }

  static from(status: number, body: unknown): ApiError {
    const b = (body ?? {}) as { code?: unknown; message?: unknown };
    const code = typeof b.code === 'string' && b.code in errorMessages ? (b.code as ErrorCode) : null;
    const detail = typeof b.message === 'string' && b.message ? b.message : null;
    return new ApiError(status, code, detail, body);
  }
}

/** Текст для пользователя и «Подробнее» (message сервера) по любой ошибке */
export function describeError(e: unknown): { text: string; detail: string | null } {
  if (e instanceof ApiError) {
    const text = (e.code && errorMessages[e.code]) ?? statusFallback[e.status] ?? `Ошибка ${e.status}.`;
    return { text, detail: e.detail };
  }
  if (e instanceof TypeError) return { text: statusFallback[0], detail: e.message };
  return { text: 'Что-то пошло не так.', detail: e instanceof Error ? e.message : null };
}

export function isApiError(e: unknown, code?: ErrorCode): e is ApiError {
  return e instanceof ApiError && (code === undefined || e.code === code);
}
