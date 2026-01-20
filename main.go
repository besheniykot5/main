package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/robfig/cron/v3"
)

// Структуры данных
type User struct {
	ID           int64                  `json:"id"`
	Username     string                 `json:"username"`
	FirstName    string                 `json:"first_name"`
	LastName     string                 `json:"last_name"`
	IsRegistered bool                   `json:"is_registered"`
	State        string                 `json:"state"`
	TempData     map[string]interface{} `json:"temp_data"`
}

type Exercise struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type TrainingDay struct {
	Day      string `json:"day"`  // Понедельник, Вторник и т.д.
	Time     string `json:"time"` // Время в формате "15:04"
	UserID   int64  `json:"user_id"`
	IsActive bool   `json:"is_active"`
}

// Глобальные переменные
var (
	bot               *tgbotapi.BotAPI
	users             = make(map[int64]*User)
	trainings         = make(map[int64][]TrainingDay)
	muscleGroups      = map[string][]string{}
	exercisesDatabase = map[string]Exercise{}
	cronScheduler     = cron.New()
)

// Константы для состояний
const (
	StateMainMenu          = "main_menu"
	StateRegistration      = "registration"
	StateMuscleSelection   = "muscle_selection"
	StateExerciseSelection = "exercise_selection"
	StateTrainingDaySelect = "training_day_select"
	StateTrainingTimeInput = "training_time_input"
)

func init() {
	// Инициализация базы упражнений
	initExerciseDatabase()
}

func initExerciseDatabase() {
	// Группы мышц и упражнения
	muscleGroups["Грудь"] = []string{"Жим лежа", "Отжимания", "Разводка гантелей"}
	muscleGroups["Спина"] = []string{"Тяга верхнего блока", "Тяга штанги в наклоне", "Подтягивания"}
	muscleGroups["Ноги"] = []string{"Приседания", "Выпады", "Жим ногами"}
	muscleGroups["Руки"] = []string{"Бицепс со штангой", "Французский жим", "Молотки"}
	muscleGroups["Плечи"] = []string{"Жим штанги стоя", "Махи гантелями", "Тяга к подбородку"}
	muscleGroups["Пресс"] = []string{"Скручивания", "Планка", "Подъем ног"}

	// Описания упражнений
	exercisesDatabase["Жим лежа"] = Exercise{
		Name:        "Жим лежа",
		Description: "Лягте на скамью, ноги поставьте на пол. Возьмите штангу хватом шире плеч. Опустите штангу к груди, затем выжмите вверх до полного выпрямления рук. 3-4 подхода по 8-12 повторений.",
	}
	exercisesDatabase["Приседания"] = Exercise{
		Name:        "Приседания",
		Description: "Поставьте ноги на ширине плеч. Держите спину прямой, опуститесь до параллели бедер с полом, затем вернитесь в исходное положение. 4 подхода по 10-15 повторений.",
	}
	// Добавьте остальные упражнения аналогично
}

func main() {
	// Загрузка конфигурации
	token := os.Getenv("8435705924:AAHb6OCeqDI03K673ZkPqE8uxvhr_-GbRto")
	if token == "" {
		log.Fatal("TELEGRAM_BOT_TOKEN не установлен")
	}

	// Инициализация бота
	var err error
	bot, err = tgbotapi.NewBotAPI(token)
	if err != nil {
		log.Fatal(err)
	}

	bot.Debug = true
	log.Printf("Авторизован как %s", bot.Self.UserName)

	// Загрузка данных
	loadData()

	// Запуск cron для уведомлений
	cronScheduler.Start()
	scheduleAllNotifications()

	// Настройка обновлений
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)

	// Обработка сообщений
	for update := range updates {
		if update.Message != nil {
			handleMessage(update.Message)
		} else if update.CallbackQuery != nil {
			handleCallback(update.CallbackQuery)
		}
	}
}

func handleMessage(message *tgbotapi.Message) {
	userID := message.Chat.ID
	user := getUser(userID)

	// Обработка команд
	if message.IsCommand() {
		switch message.Command() {
		case "start":
			handleStart(user, message)
		case "muscles":
			handleMuscles(user)
		case "treaning":
			handleTrainingList(user)
		case "new_treaning":
			handleNewTraining(user)
		default:
			sendMessage(userID, "Неизвестная команда")
		}
		return
	}

	// Обработка текстовых сообщений по состояниям
	switch user.State {
	case StateRegistration:
		handleRegistration(user, message.Text)
	case StateTrainingTimeInput:
		handleTrainingTimeInput(user, message.Text)
	default:
		sendMainMenu(userID)
	}
}

func handleCallback(callback *tgbotapi.CallbackQuery) {
	userID := callback.Message.Chat.ID
	user := getUser(userID)
	data := callback.Data

	switch {
	case data == "register":
		handleRegistrationStart(user)
	case strings.HasPrefix(data, "muscle_"):
		muscle := strings.TrimPrefix(data, "muscle_")
		showExercises(userID, muscle)
	case strings.HasPrefix(data, "exercise_"):
		exerciseName := strings.TrimPrefix(data, "exercise_")
		showExerciseDescription(userID, exerciseName)
	case strings.HasPrefix(data, "day_"):
		day := strings.TrimPrefix(data, "day_")
		handleDaySelection(user, day)
	case data == "main_menu":
		sendMainMenu(userID)
	}

}

func handleStart(user *User, message *tgbotapi.Message) {
	if !user.IsRegistered {
		// Показать кнопку регистрации
		msg := tgbotapi.NewMessage(user.ID, "Добро пожаловать! Для начала работы необходимо зарегистрироваться.")
		msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("📝 Зарегистрироваться", "register"),
			),
		)
		bot.Send(msg)
	} else {
		sendMainMenu(user.ID)
	}
}

func handleRegistrationStart(user *User) {
	user.State = StateRegistration
	saveUser(user)

	msg := tgbotapi.NewMessage(user.ID, "Введите ваше имя для регистрации:")
	bot.Send(msg)
}

func handleRegistration(user *User, name string) {
	user.FirstName = name
	user.IsRegistered = true
	user.State = StateMainMenu
	saveUser(user)

	sendMessage(user.ID, fmt.Sprintf("Регистрация успешно завершена, %s!", name))
	sendMainMenu(user.ID)
}

func handleMuscles(user *User) {
	if !user.IsRegistered {
		sendMessage(user.ID, "Сначала необходимо зарегистрироваться!")
		return
	}

	user.State = StateMuscleSelection
	saveUser(user)

	showMuscleGroups(user.ID)
}

func showMuscleGroups(chatID int64) {
	var rows [][]tgbotapi.InlineKeyboardButton

	for muscle := range muscleGroups {
		row := tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(muscle, "muscle_"+muscle),
		)
		rows = append(rows, row)
	}

	// Кнопка возврата в главное меню
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("↩️ Главное меню", "main_menu"),
	))

	msg := tgbotapi.NewMessage(chatID, "Выберите группу мышц:")
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(rows...)
	bot.Send(msg)
}

func showExercises(chatID int64, muscle string) {
	exercises, exists := muscleGroups[muscle]
	if !exists {
		sendMessage(chatID, "Группа мышц не найдена")
		return
	}

	var rows [][]tgbotapi.InlineKeyboardButton

	for _, exercise := range exercises {
		row := tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData(exercise, "exercise_"+exercise),
		)
		rows = append(rows, row)
	}

	// Кнопки возврата
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("← Назад к группам мышц", "muscle_back"),
		tgbotapi.NewInlineKeyboardButtonData("↩️ Главное меню", "main_menu"),
	))

	msg := tgbotapi.NewMessage(chatID, fmt.Sprintf("Упражнения для %s:", muscle))
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(rows...)
	bot.Send(msg)
}

func showExerciseDescription(chatID int64, exerciseName string) {
	exercise, exists := exercisesDatabase[exerciseName]
	if !exists {
		exercise = Exercise{
			Name:        exerciseName,
			Description: "Описание для этого упражнения пока не добавлено. Рекомендуется выполнять 3-4 подхода по 8-12 повторений с правильной техникой.",
		}
	}

	text := fmt.Sprintf("🏋️ *%s*\n\n%s", exercise.Name, exercise.Description)

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "Markdown"
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("← Назад", "muscle_back"),
			tgbotapi.NewInlineKeyboardButtonData("↩️ Главное меню", "main_menu"),
		),
	)
	bot.Send(msg)
}

func handleTrainingList(user *User) {
	if !user.IsRegistered {
		sendMessage(user.ID, "Сначала необходимо зарегистрироваться!")
		return
	}

	userTrainings := trainings[user.ID]
	if len(userTrainings) == 0 {
		msg := tgbotapi.NewMessage(user.ID, "У вас пока нет запланированных тренировок.")
		msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
			tgbotapi.NewInlineKeyboardRow(
				tgbotapi.NewInlineKeyboardButtonData("➕ Добавить тренировку", "new_training"),
				tgbotapi.NewInlineKeyboardButtonData("↩️ Главное меню", "main_menu"),
			),
		)
		bot.Send(msg)
		return
	}

	var text strings.Builder
	text.WriteString("📅 *Ваши тренировки:*\n\n")

	for i, training := range userTrainings {
		status := "✅"
		if !training.IsActive {
			status = "⏸️"
		}
		text.WriteString(fmt.Sprintf("%d. %s %s в %s (МСК)\n", i+1, status, training.Day, training.Time))
	}

	msg := tgbotapi.NewMessage(user.ID, text.String())
	msg.ParseMode = "Markdown"
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("➕ Добавить еще", "new_training"),
			tgbotapi.NewInlineKeyboardButtonData("↩️ Главное меню", "main_menu"),
		),
	)
	bot.Send(msg)
}

func handleNewTraining(user *User) {
	if !user.IsRegistered {
		sendMessage(user.ID, "Сначала необходимо зарегистрироваться!")
		return
	}

	user.State = StateTrainingDaySelect
	saveUser(user)

	showDaySelection(user.ID)
}

func showDaySelection(chatID int64) {
	days := []string{"Понедельник", "Вторник", "Среда", "Четверг", "Пятница", "Суббота", "Воскресенье"}

	var rows [][]tgbotapi.InlineKeyboardButton
	var currentRow []tgbotapi.InlineKeyboardButton

	for i, day := range days {
		btn := tgbotapi.NewInlineKeyboardButtonData(day[:3], "day_"+day)
		currentRow = append(currentRow, btn)

		if (i+1)%3 == 0 || i == len(days)-1 {
			rows = append(rows, currentRow)
			currentRow = []tgbotapi.InlineKeyboardButton{}
		}
	}

	// Кнопка отмены
	rows = append(rows, tgbotapi.NewInlineKeyboardRow(
		tgbotapi.NewInlineKeyboardButtonData("↩️ Главное меню", "main_menu"),
	))

	msg := tgbotapi.NewMessage(chatID, "Выберите день недели для тренировки:")
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(rows...)
	bot.Send(msg)
}

func handleDaySelection(user *User, day string) {
	user.State = StateTrainingTimeInput
	user.TempData = map[string]interface{}{
		"selected_day": day,
	}
	saveUser(user)

	msg := tgbotapi.NewMessage(user.ID, fmt.Sprintf("Выбран день: %s\n\nВведите время тренировки в формате ЧЧ:ММ (по московскому времени):\nНапример: 18:30", day))
	bot.Send(msg)
}

func handleTrainingTimeInput(user *User, timeStr string) {
	// Проверка формата времени
	_, err := time.Parse("15:04", timeStr)
	if err != nil {
		sendMessage(user.ID, "Неверный формат времени. Используйте ЧЧ:ММ (например, 18:30)")
		return
	}

	day, _ := user.TempData["selected_day"].(string)

	// Создание новой тренировки
	newTraining := TrainingDay{
		Day:      day,
		Time:     timeStr,
		UserID:   user.ID,
		IsActive: true,
	}

	// Добавление тренировки
	trainings[user.ID] = append(trainings[user.ID], newTraining)

	// Сброс состояния
	user.State = StateMainMenu
	user.TempData = nil
	saveUser(user)

	// Планирование уведомления
	scheduleNotification(newTraining)

	// Сохранение данных
	saveData()

	// Подтверждение
	msg := tgbotapi.NewMessage(user.ID, fmt.Sprintf("✅ Тренировка добавлена!\n📅 %s в %s (МСК)", day, timeStr))
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📋 Мои тренировки", "show_trainings"),
			tgbotapi.NewInlineKeyboardButtonData("↩️ Главное меню", "main_menu"),
		),
	)
	bot.Send(msg)
}

func sendMainMenu(chatID int64) {
	user := getUser(chatID)
	user.State = StateMainMenu
	saveUser(user)

	text := "🏋️ *Главное меню*\n\nВыберите раздел:"

	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "Markdown"
	msg.ReplyMarkup = tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("💪 Группы мышц", "muscles"),
		),
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("📅 Мои тренировки", "show_trainings"),
			tgbotapi.NewInlineKeyboardButtonData("➕ Новая тренировка", "new_training"),
		),
	)
	bot.Send(msg)
}

func sendMessage(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	bot.Send(msg)
}

func getUser(userID int64) *User {
	if user, exists := users[userID]; exists {
		return user
	}

	// Создание нового пользователя
	user := &User{
		ID:       userID,
		State:    StateMainMenu,
		TempData: make(map[string]interface{}),
	}
	users[userID] = user
	return user
}

func saveUser(user *User) {
	users[user.ID] = user
	saveData()
}

// Уведомления
func scheduleNotification(training TrainingDay) {
	if !training.IsActive {
		return
	}

	// Преобразуем день недели в cron формат (0-6, где 0 = воскресенье)
	dayMap := map[string]int{
		"Воскресенье": 0,
		"Понедельник": 1,
		"Вторник":     2,
		"Среда":       3,
		"Четверг":     4,
		"Пятница":     5,
		"Суббота":     6,
	}

	dayOfWeek, exists := dayMap[training.Day]
	if !exists {
		return
	}

	// Парсим время
	timeParts := strings.Split(training.Time, ":")
	if len(timeParts) != 2 {
		return
	}

	// Создаем cron выражение (минуты часы * * день_недели)
	// Moscow time (UTC+3)
	cronExpr := fmt.Sprintf("0 %s %s * * %d", timeParts[1], timeParts[0], dayOfWeek)

	cronScheduler.AddFunc(cronExpr, func() {
		sendTrainingReminder(training.UserID, training)
	})
}

func scheduleAllNotifications() {
	for _, userTrainings := range trainings {
		for _, training := range userTrainings {
			scheduleNotification(training)
		}
	}
}

func sendTrainingReminder(userID int64, training TrainingDay) {
	text := fmt.Sprintf("⏰ *Напоминание о тренировке!*\n\n📅 %s в %s\n\nНе забудьте провести тренировку! 💪", training.Day, training.Time)

	msg := tgbotapi.NewMessage(userID, text)
	msg.ParseMode = "Markdown"
	bot.Send(msg)
}

// Сохранение и загрузка данных
func saveData() {
	// Сохранение пользователей
	usersData, _ := json.MarshalIndent(users, "", "  ")
	os.WriteFile("users.json", usersData, 0644)

	// Сохранение тренировок
	trainingsData, _ := json.MarshalIndent(trainings, "", "  ")
	os.WriteFile("trainings.json", trainingsData, 0644)
}

func loadData() {
	// Загрузка пользователей
	if data, err := os.ReadFile("users.json"); err == nil {
		json.Unmarshal(data, &users)
	}

	// Загрузка тренировок
	if data, err := os.ReadFile("trainings.json"); err == nil {
		json.Unmarshal(data, &trainings)
	}
}
