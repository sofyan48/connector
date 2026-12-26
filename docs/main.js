/* Main Menu */
$("#rwdmenubtn").on("click", function(){
    $("#mainmenu").slideToggle("fast");
})

//Handle resize 
$(window).on("resize", function(){
    if (window.innerWidth > 960){
        $("#mainmenu").show();
    }else{
        $("#mainmenu").hide();
    }
})

/*
    Download
*/

$('#download .menu .item').tab();

/* RWD */
window.addEventListener('scroll', function() {
    var scrollPosition = window.scrollY || window.pageYOffset;
    var windowHeight = window.innerHeight;
    var hiddenDiv = document.querySelector('#backToTopBtn');

    if (scrollPosition > windowHeight / 2) {
    hiddenDiv.style.display = 'block';
    } else {
    hiddenDiv.style.display = 'none';
    }
});


function backToTop(){
    $('html, body').animate({scrollTop : 0},800, function(){
        window.location.hash = "";
    });
}