from django.contrib import admin
from django.urls import include, path

admin.site.site_header = "Encurta · administração"
admin.site.site_title = "Encurta"
admin.site.index_title = "Painel administrativo"

urlpatterns = [
    path("admin/", admin.site.urls),
    path("", include("links.urls")),
]
