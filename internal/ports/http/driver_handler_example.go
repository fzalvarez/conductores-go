package http

// Ejemplo de cómo agregar anotaciones Swagger a tus handlers:

// GetDriver godoc
// @Summary      Obtener conductor por ID
// @Description  Obtiene los detalles de un conductor específico
// @Tags         drivers
// @Accept       json
// @Produce      json
// @Param        id   path      string  true  "Driver ID"
// @Success      200  {object}  map[string]interface{}
// @Failure      404  {object}  map[string]string
// @Failure      500  {object}  map[string]string
// @Security     BearerAuth
// @Router       /drivers/{id} [get]
// func (h *DriverHandler) GetDriver(w http.ResponseWriter, r *http.Request) {
//     // implementation
// }

// CreateDriver godoc
// @Summary      Crear nuevo conductor
// @Description  Crea un nuevo conductor en el sistema
// @Tags         drivers
// @Accept       json
// @Produce      json
// @Param        driver  body      map[string]interface{}  true  "Driver data"
// @Success      201     {object}  map[string]interface{}
// @Failure      400     {object}  map[string]string
// @Failure      500     {object}  map[string]string
// @Security     BearerAuth
// @Router       /drivers [post]
// func (h *DriverHandler) CreateDriver(w http.ResponseWriter, r *http.Request) {
//     // implementation
// }

// ListDrivers godoc
// @Summary      Listar conductores
// @Description  Obtiene una lista paginada de conductores
// @Tags         drivers
// @Accept       json
// @Produce      json
// @Param        page      query     int     false  "Page number"  default(1)
// @Param        pageSize  query     int     false  "Page size"    default(20)
// @Param        status    query     string  false  "Filter by status"
// @Success      200       {object}  map[string]interface{}
// @Failure      400       {object}  map[string]string
// @Failure      500       {object}  map[string]string
// @Security     BearerAuth
// @Router       /drivers [get]
// func (h *DriverHandler) ListDrivers(w http.ResponseWriter, r *http.Request) {
//     // implementation
// }
