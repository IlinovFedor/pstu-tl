// Тексты ошибок для пользователя. Единственное место, где ErrorCode превращается в русский текст.
import type { ErrorCode } from './types';

export const errorMessages: Record<ErrorCode, string> = {
  codeBadRequest: 'Сервер не принял данные. Проверьте поля и повторите.',
  codeUnauthorized: 'Неверный логин или пароль.',
  codeForbidden: 'Недостаточно прав для этой операции.',
  codeUnknownYear: 'Учебный год не найден.',
  codeTeacherNotFound: 'Преподаватель не найден или пользователь не преподаватель.',
  codeUnknownGroup: 'Группа не найдена.',
  codeUnknownDiscipline: 'Дисциплина не найдена.',
  codeUnknownFaculty: 'Факультет не найден.',
  codeUnknownSpecialization: 'Специальность не найдена.',
  codeUnknownDepartment: 'Кафедра не найдена.',
  codeUnknownBuilding: 'Корпус не найден.',
  codeUnknownClassroom: 'Аудитория не найдена.',
  codeUnknownUser: 'Пользователь не найден.',
  codeFileNotFound: 'Файл не найден.',
  codeUnknownRecord: 'Запись не найдена.',
  codeUnknownLogSet: 'Операция не найдена.',
  codeCannotRevert: 'Эту операцию нельзя откатить при текущем состоянии данных. Ничего не изменилось.',
  codeDuplicateFileName: 'Файл с таким именем уже загружен в этот год.',
  codeDuplicateFileData: 'Шахматка с тем же планом уже загружена в этот год.',
  codeInvalidFileData: 'Файл не читается как шахматка, в нём нет строк или есть ошибки.',
  codeLiveFileExists: 'В году уже есть шахматка. Удалите её, чтобы загрузить новую: строки сведутся с записями, распределение сохранится.',
  codeDuplicateLogin: 'Такой логин уже занят, в том числе удалённым пользователем.',
  codeDuplicateName: 'Такое имя уже занято, в том числе удалённой записью справочника.',
  codeTeacherHasHours: 'У пользователя есть часы в записях, поэтому он не может перестать быть преподавателем.',
  codeNotImplemented: 'Эта функция ещё не реализована на сервере.',
  codeInternal: 'Внутренняя ошибка сервера. Повторите позже.',
};

const statusFallback: Record<number, string> = {
  0: 'Нет связи с сервером.',
  400: errorMessages.codeBadRequest,
  401: errorMessages.codeUnauthorized,
  403: errorMessages.codeForbidden,
  404: 'Не найдено.',
  409: 'Конфликт состояния данных.',
  500: errorMessages.codeInternal,
  501: errorMessages.codeNotImplemented,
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
