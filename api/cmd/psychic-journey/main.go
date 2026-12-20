package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"

	"github.com/dhoinka/psychic-journey/internal/firestore"
	"github.com/dhoinka/psychic-journey/internal/handler"
	"github.com/dhoinka/psychic-journey/internal/logging"
)

func main() {
	logger := logging.NewGCPLogger(os.Stdout)
	slog.SetDefault(logger)

	slog.Info("Starting Psychic Journey")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGKILL)
	defer stop()

	godotenv.Load()
	projectID := os.Getenv("GCP_PROJECT_ID")

	firestoreClient, err := firestore.NewFirestoreClient(ctx)
	if err != nil {
		slog.Error("Error creating Firestore firestore", "error", err)
		return
	}
	defer firestoreClient.Close()

	tasks := handler.NewTaskHandler(firestoreClient)
	e := echo.New()
	e.Logger = logger
	registerMiddleware(e, projectID)

	registerTaskRoutes(e, tasks)

	server := echo.StartConfig{
		Address:         ":8080",
		GracefulTimeout: 10 * time.Second,
		OnShutdownError: func(err error) {
			slog.Error("Failed to gracefully shut down server", "error", err)
		},
	}

	if err := server.Start(ctx, e); err != nil {
		slog.Error("Failed to start server", "error", err)
	}
}

func registerMiddleware(e *echo.Echo, projectID string) {
	e.Use(logging.TraceMiddleware(projectID))
	e.Use(logging.RequestLoggerMiddleware())
}

func registerTaskRoutes(e *echo.Echo, tasks *handler.TaskHandler) {
	e.GET("/", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "Psychic Journey"})
	})
	e.GET("/healthz", func(c *echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	})

	e.POST("/tasks", tasks.Create)
	e.GET("/tasks", tasks.List)
	e.GET("/tasks/:id", tasks.Get)
	e.PUT("/tasks/:id", tasks.Update)
	e.POST("/tasks/:id/restore", tasks.Restore)
	e.DELETE("/tasks/trash", tasks.EmptyTrash)
	e.DELETE("/tasks/:id/permanent", tasks.DeleteForever)
	e.DELETE("/tasks/:id", tasks.Delete)
	e.POST("/tasks/:id/subtasks", tasks.CreateSubtask)
	e.PATCH("/tasks/:id/subtasks/:subtaskId", tasks.UpdateSubtask)
	e.DELETE("/tasks/:id/subtasks/:subtaskId", tasks.DeleteSubtask)
	e.GET("/lists", tasks.ListTaskLists)
	e.POST("/lists", tasks.CreateTaskList)
	e.PATCH("/lists/:id", tasks.UpdateTaskList)
}
